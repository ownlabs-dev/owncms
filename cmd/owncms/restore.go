package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/backup"
	"github.com/ownlabs-dev/owncms/internal/backup/repo"
	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/target"
)

const restoreUsage = `usage: owncms restore -list [flags]
       owncms restore -snapshot <id|latest> [flags]

Restores a whole instance from a place with backups into an empty data
directory (-data; created if it does not exist) and, with -database, an
empty Postgres database. The place is described as for "owncms backup"
(-target). Asks for the recovery key (or reads it from -recovery-key-file,
from ` + recoveryKeyEnv + `, or from standard input when that is not a
terminal). OwnCMS must not run on that data directory. Nothing is
overwritten: what is in the way stops the restore.

`

func runRestore(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fl := flag.NewFlagSet("restore", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.Usage = func() { fmt.Fprint(fl.Output(), restoreUsage); fl.PrintDefaults() }
	dataDir := fl.String("data", "/data", "data directory to restore into")
	database := fl.String("database", "", "an empty Postgres database to restore the data into (postgres://…); empty keeps it in SQLite in the data directory")
	targetFile := fl.String("target", "", "settings of the place (mode 0600; default <data>/"+target.DefaultFile+"); "+target.EnvPrefix+"* variables override them")
	list := fl.Bool("list", false, "list the backups at the place and stop")
	snapshot := fl.String("snapshot", "", "the backup to restore: its id (see -list) or latest")
	keyFile := fl.String("recovery-key-file", "", "read the recovery key from this file instead of asking for it")
	if err := parseFlags(fl, args, lookupDataOnly); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("restore: unexpected argument %q", fl.Arg(0))
	}
	if *list == (*snapshot != "") {
		fl.Usage()
		return errors.New("restore needs either -list or -snapshot")
	}
	if *database != "" && !strings.HasPrefix(*database, "postgres://") && !strings.HasPrefix(*database, "postgresql://") {
		return errors.New("-database must be empty (SQLite in the data directory) or a postgres:// URL")
	}
	if *targetFile == "" {
		*targetFile = filepath.Join(*dataDir, target.DefaultFile)
	}
	if !*list {
		// owncms serve holds the lock while it runs; the restore holds it
		// until it ends, so serve cannot start on a half-restored
		// directory.
		if _, err := os.Stat(*dataDir); err == nil {
			lock, err := lockDataDir(*dataDir)
			if errors.Is(err, errDataDirInUse) {
				return fmt.Errorf("restore: owncms serve (or another restore) is running on %s; stop it first", *dataDir)
			}
			if err != nil {
				return fmt.Errorf("restore: %w", err)
			}
			defer lock.Close()
		}
	}
	cfg, err := loadTarget(*targetFile)
	if err != nil {
		return err
	}
	// Before Ctrl-C is caught below, so it still ends the program at the
	// prompt.
	key, err := readRecoveryKey(*keyFile, stdin, stderr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return restore(ctx, cfg, key, *dataDir, *list, *snapshot, *database, stdout, stderr)
}

// restore lists the backups at the place or restores one into dataDir.
func restore(ctx context.Context, cfg target.Config, key repo.RecoveryKey, dataDir string, list bool, snapshot, database string,
	stdout, stderr io.Writer) error {
	fmt.Fprintf(stderr, "Place: %s\n", cfg)
	place, err := target.Open(ctx, cfg.Settings, cfg.Secrets)
	if err != nil {
		return err
	}
	defer place.Close()
	r, err := repo.Open(ctx, place, key, repo.Options{})
	if err != nil {
		return err
	}
	if list {
		return listSnapshots(ctx, r, stdout, stderr)
	}
	id, err := backup.ResolveSnapshot(ctx, r, snapshot)
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, "Restoring backup %s into %s\n", cleanText(id), dataDir)
	start := time.Now()
	last := start
	rep, err := backup.RestoreDataDir(ctx, r, id, dataDir, backup.RestoreOptions{
		Database: database,
		Prepare: func(ctx context.Context, st *store.Store, box *panzerschrank.Box) error {
			// Sets up the tables of the sign-in, so they come back whole.
			_, err := control.New(ctx, control.Config{Store: st, Secrets: box, Version: version})
			return err
		},
		Progress: func(p repo.RestoreProgress) {
			if now := time.Now(); now.Sub(last) >= 2*time.Second {
				last = now
				fmt.Fprintf(stderr, "  %d files, %s\n", p.Files, control.SizeText(p.Bytes))
			}
		},
	})
	if err != nil {
		if rep.Files+rep.Dirs > 0 {
			fmt.Fprintf(stderr, "The restore stopped after %d files; what it wrote is still there. Empty the data directory (and the database) before trying again.\n", rep.Files)
		}
		return err
	}
	if len(rep.Skipped) > 0 {
		fmt.Fprintf(stderr, "Not restored (unknown to this OwnCMS): %s\n", cleanText(strings.Join(rep.Skipped, ", ")))
	}
	fmt.Fprintf(stderr, "Restored: %d files, %d folders, %s; the database %s", rep.Files, rep.Dirs, control.SizeText(rep.Bytes), rep.Database)
	if rep.Rows > 0 {
		fmt.Fprintf(stderr, " (%d rows)", rep.Rows)
	}
	fmt.Fprintf(stderr, " in %s.\n", time.Since(start).Round(time.Second))
	how := "owncms serve -data " + dataDir
	if database != "" {
		how += " -database <the same URL>"
	}
	fmt.Fprintf(stderr, "Start OwnCMS on it: %s\n", how)
	return nil
}

// readRecoveryKey reads the key from file, else from recoveryKeyEnv, else
// from the terminal without echo, else the first line of stdin. Never from
// a flag: flags end up in the shell history and the process list.
func readRecoveryKey(file string, stdin io.Reader, stderr io.Writer) (repo.RecoveryKey, error) {
	var text string
	switch {
	case file == "" && os.Getenv(recoveryKeyEnv) != "":
		text = os.Getenv(recoveryKeyEnv)
	case file != "":
		f, err := os.Open(file)
		if err != nil {
			return repo.RecoveryKey{}, err
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			return repo.RecoveryKey{}, err
		}
		if !fi.Mode().IsRegular() {
			return repo.RecoveryKey{}, fmt.Errorf("restore: %s is not a file", file)
		}
		b, err := io.ReadAll(io.LimitReader(f, maxKeyFile))
		if err != nil {
			return repo.RecoveryKey{}, err
		}
		text = string(b)
	case isTerminal(stdin):
		fmt.Fprint(stderr, "Recovery key: ")
		tty := stdin.(*os.File)
		echo := exec.Command("stty", "-echo")
		echo.Stdin = tty
		hidden := echo.Run() == nil
		echoOn := func() {
			if hidden {
				on := exec.Command("stty", "echo")
				on.Stdin = tty
				on.Run()
			}
		}
		// Ctrl-C at the prompt ends the program, with the echo back on.
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		done := make(chan struct{})
		go func() {
			select {
			case <-sig:
				echoOn()
				fmt.Fprintln(stderr)
				os.Exit(130)
			case <-done:
			}
		}()
		line, err := bufio.NewReader(io.LimitReader(tty, maxKeyFile)).ReadString('\n')
		signal.Stop(sig)
		close(done)
		echoOn()
		fmt.Fprintln(stderr)
		if err != nil && !errors.Is(err, io.EOF) {
			return repo.RecoveryKey{}, err
		}
		text = line
	default:
		line, err := bufio.NewReader(io.LimitReader(stdin, maxKeyFile)).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return repo.RecoveryKey{}, err
		}
		text = line
	}
	if strings.TrimSpace(text) == "" {
		return repo.RecoveryKey{}, errors.New("restore: no recovery key given")
	}
	return repo.ParseRecoveryKey(text)
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&fs.ModeCharDevice != 0
}
