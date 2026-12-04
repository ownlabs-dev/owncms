package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// runAdmin is local recovery on the server's command line: whoever can run
// it can read the data directory and the database anyway.
func runAdmin(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "reset-password" {
		fmt.Fprint(stderr, usage)
		return errors.New("unknown admin command; use: owncms admin reset-password <email>")
	}
	fs := flag.NewFlagSet("admin reset-password", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", "/data", "data directory")
	database := fs.String("database", "", "Postgres URL, as for serve; empty means SQLite in the data directory")
	if err := parseFlags(fs, args[1:], os.LookupEnv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: owncms admin reset-password [-data DIR] [-database URL] <email>")
	}
	if *database == "" {
		if _, err := os.Stat(*data); err != nil {
			return fmt.Errorf("no OwnCMS data in %s: %w", *data, err)
		}
	}
	st, err := openStore(*data, *database)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	svc, err := control.New(ctx, control.Config{Store: st, Version: version})
	if err != nil {
		return err
	}
	pw := control.NewPassword()
	if err := svc.ResetPassword(ctx, fs.Arg(0), pw); err != nil {
		if control.KindOf(err) == control.NotFound {
			return fmt.Errorf("there is nobody with the address %s", fs.Arg(0))
		}
		return err
	}
	fmt.Fprintf(stdout, "New password for %s (shown only now; every session of theirs has ended):\n%s\n", store.NormalizeEmail(fs.Arg(0)), pw)
	return nil
}
