package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/backup"
	"github.com/ownlabs-dev/owncms/internal/backup/repo"
	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/target"
)

// Backups from the command line, adapted from OwnMail's
// `ownmail backup-target`:
//
//	owncms backup init|run|list|prune|check|forget [flags]
//
// Everything happens in this process, as the user running it: it reads the
// data directory and the database and talks to the place. The settings
// come from a JSON file (target.Load) and OWNCMS_BACKUP_* variables; the
// recovery key is kept in <data>/backup-target.key, sealed with
// <data>/secret.key. These places are separate from those set up in the
// administration.

const (
	// recoveryKeyFile holds the recovery key in the data directory, sealed
	// with secret.key, so later runs can open the place.
	recoveryKeyFile = "backup-target.key"
	// recoveryKeyPurpose seals that file; part of the stored format, never
	// change it.
	recoveryKeyPurpose = "owncms:backup:command-line-recovery-key"
	// recoveryKeyEnv, if set, gives the recovery key instead of the file.
	recoveryKeyEnv = "OWNCMS_BACKUP_RECOVERY_KEY"
	// maxKeyFile bounds what is read of a key file.
	maxKeyFile = 4 << 10
)

const backupUsage = `usage: owncms backup <command> [flags]

commands:
  init    set up an empty place for backups and print its recovery key (once)
  run     back up this instance to the place
  list    list the backups there
  prune   remove old backups by a retention rule
  check   check that every backup there is complete
  forget  remove one backup that cannot be read any more (its id as argument)

The place's settings are a JSON file (-target, default
<data>/backup-target.json, mode 0600); OWNCMS_BACKUP_* variables override
them. Run "owncms backup <command> -h" for the flags of a command.
`

// lookupDataOnly takes only the data directory and the database from the
// environment (OWNCMS_DATA, OWNCMS_DATABASE): the other flags of these
// commands are not settings of the server.
func lookupDataOnly(name string) (string, bool) {
	if name != envName("data") && name != envName("database") {
		return "", false
	}
	return os.LookupEnv(name)
}

func runBackup(args []string, stdout, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return backupCommand(ctx, args, stdout, stderr)
}

func backupCommand(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprint(stderr, backupUsage)
		return errors.New("backup needs a command")
	}
	op, args := args[0], args[1:]
	switch op {
	case "init", "run", "list", "prune", "check", "forget":
	case "help":
		fmt.Fprint(stdout, backupUsage)
		return nil
	default:
		fmt.Fprint(stderr, backupUsage)
		return fmt.Errorf("unknown backup command %q", op)
	}
	fl := flag.NewFlagSet("backup "+op, flag.ContinueOnError)
	fl.SetOutput(stderr)
	dataDir := fl.String("data", "/data", "data directory")
	database := fl.String("database", "", "Postgres URL, as for serve; empty means SQLite in the data directory")
	targetFile := fl.String("target", "", "settings of the place (mode 0600; default <data>/"+target.DefaultFile+"); "+target.EnvPrefix+"* variables override them")
	keyFile := fl.String("key-file", "", "the recovery key, sealed with the data directory's secret key (default <data>/"+recoveryKeyFile+"; "+recoveryKeyEnv+" overrides it)")
	cacheDir := fl.String("cache", "", "local cache that saves reading unchanged files again (default <data>/"+control.BackupCacheDir+"; \"\": none)")
	var (
		dryRun, readData *bool
		policy           repo.Policy
	)
	switch op {
	case "prune":
		fl.IntVar(&policy.Last, "keep-last", 0, "keep the newest n backups")
		fl.IntVar(&policy.Daily, "keep-daily", 7, "keep the newest backup of each of the last n days")
		fl.IntVar(&policy.Weekly, "keep-weekly", 4, "keep the newest backup of each of the last n weeks")
		fl.IntVar(&policy.Monthly, "keep-monthly", 6, "keep the newest backup of each of the last n months")
		dryRun = fl.Bool("dry-run", false, "only show what would be removed")
	case "check":
		readData = fl.Bool("read-data", false, "download and verify every piece (slow, reads every backup in full)")
	}
	if err := parseFlags(fl, args, lookupDataOnly); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	var forgetID string
	if op == "forget" {
		if fl.NArg() != 1 {
			return errors.New("forget needs the id of one backup (see \"owncms backup list\")")
		}
		forgetID = fl.Arg(0)
	} else if fl.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fl.Arg(0))
	}
	if *targetFile == "" {
		*targetFile = filepath.Join(*dataDir, target.DefaultFile)
	}
	if *keyFile == "" {
		*keyFile = filepath.Join(*dataDir, recoveryKeyFile)
	}
	if !flagSet(fl, "cache") {
		*cacheDir = filepath.Join(*dataDir, control.BackupCacheDir)
	}
	if policy.Last < 0 || policy.Daily < 0 || policy.Weekly < 0 || policy.Monthly < 0 {
		return errors.New("the -keep-* numbers must not be negative")
	}

	cfg, err := loadTarget(*targetFile)
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, "Place: %s\n", cfg)
	opts := repoOptions(*cacheDir, stderr)
	if op == "init" {
		return targetInit(ctx, cfg, *dataDir, *keyFile, opts, stdout)
	}
	key, err := storedRecoveryKey(*keyFile, *dataDir)
	if err != nil {
		return err
	}
	var parts []repo.Part
	if op == "run" {
		st, err := openForBackup(ctx, *dataDir, *database)
		if err != nil {
			return err
		}
		defer st.Close()
		parts = backup.Parts(ctx, *dataDir, st)
	}
	place, err := target.Open(ctx, cfg.Settings, cfg.Secrets)
	if err != nil {
		return err
	}
	defer place.Close()
	r, err := repo.Open(ctx, place, key, opts)
	if err != nil {
		return err
	}
	if op == "run" || op == "prune" {
		// Leftovers of uploads a crash cut off; only a matter of space.
		if n, err := target.RemoveTemp(ctx, place); err != nil {
			fmt.Fprintf(stderr, "Warning: could not remove leftovers of interrupted uploads: %v\n", err)
		} else if n > 0 {
			fmt.Fprintf(stderr, "Removed %d leftovers of interrupted uploads.\n", n)
		}
	}

	switch op {
	case "run":
		pr := &progressPrinter{w: stderr, every: 10 * time.Second}
		sum, err := r.Backup(ctx, parts, repo.BackupOptions{Progress: pr.print})
		if err != nil {
			return err
		}
		printBackupSummary(stderr, sum)
		fmt.Fprintln(stdout, cleanText(sum.SnapshotID))
	case "list":
		return listSnapshots(ctx, r, stdout, stderr)
	case "prune":
		sum, err := r.Prune(ctx, policy, repo.PruneOptions{DryRun: *dryRun})
		if err != nil {
			if ctx.Err() == nil && strings.Contains(err.Error(), "forget it") {
				err = fmt.Errorf("%w; to forget it: owncms backup forget <id>", err)
			}
			return err
		}
		verb := "Removed"
		if *dryRun {
			verb = "Would remove"
		}
		for _, s := range sum.Removed {
			fmt.Fprintf(stdout, "%s %s\n", strings.ToLower(verb), cleanText(s.ID))
		}
		fmt.Fprintf(stderr, "%s %d backups and %d unused pieces (%s); kept %d backups.\n",
			verb, len(sum.Removed), sum.DeletedObjects, byteSize(sum.DeletedBytes), len(sum.Kept))
	case "check":
		pr := &progressPrinter{w: stderr, every: 10 * time.Second}
		res, err := r.Check(ctx, repo.CheckOptions{ReadData: *readData, Progress: pr.check})
		if err != nil && !errors.Is(err, repo.ErrCheckFailed) {
			return err
		}
		for _, p := range res.Problems {
			fmt.Fprintln(stdout, "problem:", cleanText(p))
		}
		fmt.Fprintf(stderr, "%d backups, %d pieces in use, %d unused (removed by the next prune).\n", res.Snapshots, res.Objects, res.Unused)
		if len(res.Problems) > 0 || err != nil {
			return fmt.Errorf("the check found %d problems", len(res.Problems))
		}
		fmt.Fprintln(stderr, "No problems found.")
	case "forget":
		if err := r.Forget(ctx, forgetID); err != nil {
			return err
		}
		fmt.Fprintf(stderr, "Removed backup %s; the next prune deletes the pieces no other backup uses.\n", cleanText(forgetID))
	}
	return nil
}

// openForBackup opens the database of the data directory with every
// table of OwnCMS and its sign-in declared, so a dump holds them all.
func openForBackup(ctx context.Context, dataDir, database string) (*store.Store, error) {
	box, err := dataBox(dataDir)
	if err != nil {
		return nil, err
	}
	if database == "" {
		if _, err := os.Stat(filepath.Join(dataDir, backup.DBFile)); err != nil {
			return nil, fmt.Errorf("no OwnCMS data in %s: %w", dataDir, err)
		}
	}
	st, err := openStore(dataDir, database)
	if err != nil {
		return nil, err
	}
	if _, err := control.New(ctx, control.Config{Store: st, Secrets: box, Version: version}); err != nil {
		st.Close()
		return nil, err
	}
	return st, nil
}

// targetInit sets up the place. The sealed recovery key is stored first
// (never over an existing file), so the key is not lost when the place is
// set up but the answer does not arrive. The file is removed again only
// when the place cannot have been set up (connecting failed, or it is set
// up already); after any other error the key is shown and the file stays.
func targetInit(ctx context.Context, cfg target.Config, dataDir, keyFile string, opts repo.Options, stdout io.Writer) error {
	if _, err := os.Lstat(keyFile); err == nil {
		return fmt.Errorf("%s exists: a place was set up already (move it away to set up a new one)", keyFile)
	}
	box, err := dataBox(dataDir)
	if err != nil {
		return err
	}
	key := repo.NewRecoveryKey()
	if err := writeRecoveryKey(key, keyFile, box); err != nil {
		return fmt.Errorf("store the recovery key in %s: %w", keyFile, err)
	}
	forget := func(err error) error {
		if rerr := os.Remove(keyFile); rerr != nil {
			return fmt.Errorf("%w (and %s could not be removed: %v)", err, keyFile, rerr)
		}
		return err
	}
	place, err := target.Open(ctx, cfg.Settings, cfg.Secrets)
	if err != nil {
		return forget(err)
	}
	defer place.Close()
	r, err := repo.Init(ctx, place, key, opts)
	switch {
	case errors.Is(err, repo.ErrExists):
		return forget(fmt.Errorf("%w (to use it, give its recovery key in %s)", err, recoveryKeyEnv))
	case err != nil:
		// The config may be stored on the place: keep the key.
		fmt.Fprintf(stdout, "It is not known whether the place was set up (%v).\nIf it was, this is its recovery key.\n", err)
	default:
		fmt.Fprintf(stdout, "The place is set up (id %s).\n", cleanText(r.ID()))
	}
	fmt.Fprintf(stdout, `
Recovery key:

    %s

Write it down and keep it somewhere other than this server: without it,
nobody can read the backups, also not you. It is not shown again.

This server keeps it sealed with its secret key in %s for later runs.
`, key.Reveal(), keyFile)
	if err != nil {
		return fmt.Errorf("setting up the place: %w (to try again, move %s away first)", err, keyFile)
	}
	return nil
}

// loadTarget reads and checks the settings of a place.
func loadTarget(file string) (target.Config, error) {
	cfg, err := target.Load(file)
	if err != nil {
		return target.Config{}, fmt.Errorf("settings of the place: %w", err)
	}
	if err := cfg.ApplyEnv(os.Getenv); err != nil {
		return target.Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return target.Config{}, err
	}
	return cfg, nil
}

// repoOptions makes the cache directory (0700); without it, every file is
// read in full.
func repoOptions(cacheDir string, stderr io.Writer) repo.Options {
	var opts repo.Options
	if cacheDir == "" {
		return opts
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		fmt.Fprintf(stderr, "Warning: no local cache (%v); every file is read in full\n", err)
		return opts
	}
	opts.CacheDir = cacheDir
	return opts
}

// dataBox opens the data directory's secret key without creating it.
func dataBox(dataDir string) (*panzerschrank.Box, error) {
	file := filepath.Join(dataDir, panzerschrank.KeyFile)
	if _, err := os.Lstat(file); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s does not exist: start owncms serve once first (or check -data)", file)
	}
	return panzerschrank.OpenKeyFile(file)
}

func writeRecoveryKey(key repo.RecoveryKey, keyFile string, box *panzerschrank.Box) error {
	sealed := base64.StdEncoding.EncodeToString(box.Seal([]byte(key.Reveal()), recoveryKeyPurpose)) + "\n"
	f, err := os.OpenFile(keyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(sealed); err != nil {
		f.Close()
		os.Remove(keyFile)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(keyFile)
		return err
	}
	return nil
}

// storedRecoveryKey returns the key from the environment, or from the
// sealed file.
func storedRecoveryKey(keyFile, dataDir string) (repo.RecoveryKey, error) {
	if s := os.Getenv(recoveryKeyEnv); s != "" {
		k, err := repo.ParseRecoveryKey(s)
		if err != nil {
			return repo.RecoveryKey{}, fmt.Errorf("%s: %w", recoveryKeyEnv, err)
		}
		return k, nil
	}
	f, err := os.Open(keyFile)
	if errors.Is(err, fs.ErrNotExist) {
		return repo.RecoveryKey{}, fmt.Errorf("%s does not exist: set the place up with \"owncms backup init\", or give the recovery key in %s", keyFile, recoveryKeyEnv)
	}
	if err != nil {
		return repo.RecoveryKey{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxKeyFile))
	if err != nil {
		return repo.RecoveryKey{}, err
	}
	sealed, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		return repo.RecoveryKey{}, fmt.Errorf("%s is damaged", keyFile)
	}
	box, err := dataBox(dataDir)
	if err != nil {
		return repo.RecoveryKey{}, err
	}
	plain, err := box.Open(sealed, recoveryKeyPurpose)
	if err != nil {
		return repo.RecoveryKey{}, fmt.Errorf("%s does not open with %s (another instance's key?)", keyFile, filepath.Join(dataDir, panzerschrank.KeyFile))
	}
	k, err := repo.ParseRecoveryKey(string(plain))
	clear(plain)
	if err != nil {
		return repo.RecoveryKey{}, fmt.Errorf("%s is damaged", keyFile)
	}
	return k, nil
}

// listSnapshots prints the backups on the place, newest first.
func listSnapshots(ctx context.Context, r *repo.Repo, stdout, stderr io.Writer) error {
	infos, err := r.Snapshots(ctx)
	if err != nil {
		return err
	}
	if len(infos) == 0 {
		fmt.Fprintln(stderr, "No backups there yet.")
		return nil
	}
	fmt.Fprintf(stdout, "%-34s  %-20s  %-16s  %8s  %10s  %s\n", "ID", "TIME (UTC)", "HOST", "FILES", "SIZE", "PARTS")
	for _, info := range infos {
		when := info.Time.UTC().Format("2006-01-02 15:04:05")
		s, err := r.Snapshot(ctx, info.ID)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fmt.Fprintf(stdout, "%-34s  %-20s  unreadable: %s\n", cleanText(info.ID), when, cleanText(err.Error()))
			continue
		}
		fmt.Fprintf(stdout, "%-34s  %-20s  %-16s  %8d  %10s  %s\n", cleanText(s.ID), when,
			cleanText(s.Host), s.Files, byteSize(s.Bytes), cleanText(strings.Join(s.Parts, " ")))
	}
	return nil
}

func printBackupSummary(w io.Writer, s repo.BackupSummary) {
	fmt.Fprintf(w, "Backup %s done in %s: %d files, %s; new: %s in %d pieces, uploaded %s",
		cleanText(s.SnapshotID), s.Duration.Round(time.Second), s.Files, byteSize(s.Bytes), byteSize(s.NewBytes), s.NewObjects, byteSize(s.Uploaded))
	if s.CachedFiles > 0 {
		fmt.Fprintf(w, "; %d files unchanged since the last run", s.CachedFiles)
	}
	fmt.Fprintln(w)
	if s.Skipped <= 0 {
		return
	}
	// Names are quoted (%q), so any bytes in them are shown escaped and
	// cannot steer the terminal.
	fmt.Fprintf(w, "Left out %d files that could not be read (the rest of the backup is complete):\n", s.Skipped)
	for _, e := range s.SkippedFirst {
		fmt.Fprintf(w, "  %q: %s\n", e.Path, cleanText(e.Reason))
	}
	if more := s.Skipped - int64(len(s.SkippedFirst)); more > 0 {
		fmt.Fprintf(w, "  … and %d more\n", more)
	}
}

// progressPrinter writes a progress line at most every so often.
type progressPrinter struct {
	w     io.Writer
	every time.Duration
	mu    sync.Mutex
	last  time.Time
}

func (p *progressPrinter) due() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if p.last.IsZero() {
		p.last = now
		return false
	}
	if now.Sub(p.last) < p.every {
		return false
	}
	p.last = now
	return true
}

func (p *progressPrinter) print(b repo.BackupProgress) {
	if p.due() {
		fmt.Fprintf(p.w, "… %s: %d files, %s read, %s new, %s uploaded\n", cleanText(b.Part), b.Files, byteSize(b.Bytes), byteSize(b.NewBytes), byteSize(b.Uploaded))
	}
}

func (p *progressPrinter) check(c repo.CheckProgress) {
	if p.due() {
		fmt.Fprintf(p.w, "… read %d of %d pieces\n", c.Read, c.Total)
	}
}

// flagSet reports whether the flag name was given.
func flagSet(fl *flag.FlagSet, name string) bool {
	found := false
	fl.Visit(func(f *flag.Flag) { found = found || f.Name == name })
	return found
}

// cleanText replaces control characters, so text from the network cannot
// steer the terminal, and cuts it to a sane length.
func cleanText(s string) string {
	if len(s) > 2000 {
		s = s[:2000] + "…"
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return '?'
		}
		return r
	}, s)
}

func byteSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
