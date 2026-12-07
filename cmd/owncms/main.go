// Command owncms is OwnCMS, a content management system built for AI
// programs: one process with the administration (web interface, API and
// an MCP endpoint) and the content of its sites.
//
//	owncms serve                         run it
//	owncms version                       print the version
//	owncms admin reset-password <email>  set a new password for a person
//	owncms backup <command>              back up to a place (init, run, list, prune, check, forget)
//	owncms restore                       restore a whole instance from a backup
//	owncms updater                       the update container (Docker)
package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

const usage = `usage:
  owncms serve [flags]                        run OwnCMS
  owncms version                              print the version
  owncms admin reset-password [-data DIR] [-database URL] <email>
                                              set a new password for a person (printed once)
  owncms backup init|run|list|prune|check|forget [flags]
                                              back up to a place set up in a file
  owncms restore -list|-snapshot ID [flags]   restore a whole instance from a backup
  owncms updater [flags]                      the update container: replaces OwnCMS's container with a
                                              new release when an admin asks, and goes back if it fails

Run "owncms <command> -h" for the flags of a command. Every flag can also
be set in the environment as OWNCMS_<NAME> (for example OWNCMS_DATA=/data,
OWNCMS_DATABASE=postgres://...); a flag on the command line wins.
`

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "owncms:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("no command given")
	}
	switch args[0] {
	case "serve":
		return runServe(args[1:])
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, "owncms", version)
		return nil
	case "admin":
		return runAdmin(args[1:], stdout, stderr)
	case "backup":
		return runBackup(args[1:], stdout, stderr)
	case "restore":
		return runRestore(args[1:], os.Stdin, stdout, stderr)
	case "updater":
		return runUpdater(args[1:])
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	}
	fmt.Fprint(stderr, usage)
	return fmt.Errorf("unknown command %q", args[0])
}
