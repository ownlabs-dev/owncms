package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/api"
	"github.com/ownlabs-dev/owncms/internal/content"
	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/mcp"
	"github.com/ownlabs-dev/owncms/internal/timeouts"
	"github.com/ownlabs-dev/owncms/internal/updates"
	"github.com/ownlabs-dev/owncms/internal/webui"
)

type serveFlags struct {
	data, database, listen, trustedProxies, url string
	insecureHTTP, webhooksAllowPrivate          bool
	maxUploadMB                                 int
	updatesDir                                  string
	updateCheck                                 bool
}

func serveFlagSet(f *serveFlags) *flag.FlagSet {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.StringVar(&f.data, "data", "/data", "data directory: secret key, the SQLite database, uploaded files")
	fs.StringVar(&f.database, "database", "", "Postgres to keep the data in, as postgres://user:password@host:5432/name?sslmode=require; empty keeps it in SQLite in the data directory")
	fs.StringVar(&f.listen, "listen", ":8080", "address of the web interface and the API (plain HTTP, meant to sit behind a reverse proxy)")
	fs.StringVar(&f.trustedProxies, "trusted-proxies", "", "addresses or CIDRs of reverse proxies whose X-Forwarded-For and X-Forwarded-Proto are believed, separated by commas")
	fs.StringVar(&f.url, "url", "", "the address OwnCMS is reached at, such as https://cms.example.com, for the links in llms.txt and Markdown; empty takes it from each request")
	fs.IntVar(&f.maxUploadMB, "max-upload", control.DefaultMaxUpload>>20, "the largest image or file that can be uploaded, in MB")
	fs.BoolVar(&f.insecureHTTP, "insecure-http", false, "let the session cookie work over plain HTTP on any host name (only for test setups without HTTPS; localhost always works)")
	fs.BoolVar(&f.webhooksAllowPrivate, "webhooks-allow-private", false, "let webhooks call addresses on this machine or the local network, also over plain http (only for trying webhooks out locally, never in production)")
	fs.StringVar(&f.updatesDir, "updates-dir", "", "volume shared with the update container (owncms updater), which then updates OwnCMS when an admin asks; empty for none")
	fs.BoolVar(&f.updateCheck, "update-check", true, "look for new versions every 6 hours (asks the list of releases; nothing about this server is sent); false turns it off for good")
	return fs
}

func runServe(args []string) error {
	var f serveFlags
	fs := serveFlagSet(&f)
	if err := parseFlags(fs, args, os.LookupEnv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("serve takes no arguments, got %q", fs.Args())
	}
	publicURL, err := parsePublicURL(f.url)
	if err != nil {
		return fmt.Errorf("-url: %w", err)
	}
	trusted, err := api.ParseTrustedProxies(f.trustedProxies)
	if err != nil {
		return fmt.Errorf("-trusted-proxies: %w", err)
	}
	data, err := filepath.Abs(f.data)
	if err != nil {
		return err
	}
	if err := prepareDataDir(data); err != nil {
		return err
	}
	lock, err := lockDataDir(data)
	if errors.Is(err, errDataDirInUse) {
		return fmt.Errorf("%s is in use by another owncms serve", data)
	}
	if err != nil {
		return err
	}
	defer lock.Close()

	st, err := openStore(data, f.database)
	if err != nil {
		return err
	}
	defer st.Close()
	box, err := panzerschrank.OpenKeyFile(filepath.Join(data, panzerschrank.KeyFile))
	if err != nil {
		return fmt.Errorf("secret key: %w", err)
	}

	if f.maxUploadMB < 1 || f.maxUploadMB > 10<<10 {
		return fmt.Errorf("-max-upload: give 1 to 10240 MB")
	}
	media, tmp, err := mediaDirs(data)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	svc, err := control.New(ctx, control.Config{Store: st, Secrets: box, Version: version,
		Media: media, TempDir: tmp, MaxUpload: int64(f.maxUploadMB) << 20, WebhooksAllowPrivate: f.webhooksAllowPrivate, DataDir: data,
		Releases: updates.NewClient(), UpdatesDir: f.updatesDir, UpdateCheckOff: !f.updateCheck})
	if err != nil {
		return err
	}
	if f.webhooksAllowPrivate {
		slog.Warn("webhooks may call addresses on this machine and the local network (-webhooks-allow-private); only use this to try webhooks out")
	}
	if code := svc.SetupCode(); code != "" {
		// The only way to the first admin: whoever can read this log runs
		// the server anyway.
		slog.Warn("OwnCMS is not set up yet: open /admin/ in the browser and enter this setup code to create the first admin", "setup_code", code)
	}
	controlDone := make(chan struct{})
	go func() {
		defer close(controlDone)
		svc.Run(ctx)
	}()

	apiSrv := &api.Server{Control: svc, Build: webui.Build(webui.FS()), TrustedProxies: trusted, InsecureHTTP: f.insecureHTTP}
	httpSrv := timeouts.Server(f.listen, handler(apiSrv, svc, webui.Handler(webui.FS()), publicURL))
	ln, err := net.Listen("tcp", f.listen)
	if err != nil {
		stop()
		<-controlDone
		return fmt.Errorf("-listen: %w", err)
	}
	httpDone := make(chan error, 1)
	go func() { httpDone <- httpSrv.Serve(ln) }()
	db := "sqlite"
	if f.database != "" {
		db = "postgres"
	}
	slog.Info("owncms started", "version", version, "data", data, "database", db, "listen", ln.Addr().String())

	var runErr error
	select {
	case <-ctx.Done():
	case err := <-httpDone:
		runErr = fmt.Errorf("web listener: %w", err)
	}
	stop()
	sctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(sctx)
	<-controlDone
	slog.Info("owncms stopped")
	return runErr
}

// handler routes the HTTP listener:
//
//	/api/mcp           the endpoint for AI programs
//	/api/...           the administration API
//	/content/...       the read API for websites
//	/admin, /admin/... the administration (web interface)
//	/                  leads to /admin/
//
// publicURL is the address OwnCMS is reached at ("" takes it from each
// request).
func handler(apiSrv *api.Server, svc *control.Service, ui http.Handler, publicURL string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/", apiSrv.Handler())
	mux.Handle("/api", http.RedirectHandler("/api/", http.StatusMovedPermanently))
	mux.Handle(mcp.Path, mcp.Handler(svc))
	mux.Handle(content.Path, content.Handler(svc, func(r *http.Request) string {
		if publicURL != "" {
			return publicURL
		}
		scheme := "http"
		if apiSrv.IsHTTPS(r) {
			scheme = "https"
		}
		host := r.Host
		if !hostRe.MatchString(host) {
			host = "localhost"
		}
		return scheme + "://" + host
	}))
	mux.Handle("/", ui)
	return mux
}

// hostRe is a host name or address with an optional port, as a Host header
// may carry it.
var hostRe = regexp.MustCompile(`^(\[[0-9a-fA-F:.]+\]|[A-Za-z0-9.-]+)(:[0-9]{1,5})?$`)

// parsePublicURL checks -url: http or https, a host, no more than a path.
func parsePublicURL(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("%q is not an address like https://cms.example.com", v)
	}
	return strings.TrimRight(u.String(), "/"), nil
}
