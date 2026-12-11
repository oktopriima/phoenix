// Command phoenix creates a new Go HTTP API project from the Phoenix boilerplate.
//
//	go install github.com/oktopriima/phoenix/src/cmd/phoenix@latest
//	phoenix create my-service --module gitlab.com/parknparcel/my-service
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
)

const usage = `Phoenix creates Go HTTP API projects from the Phoenix boilerplate.

Usage:
  phoenix create <name> [flags]   create a new project in ./<name>
  phoenix generate key [flags]    fill JWT_KEY and ENCRYPTION_KEY in .env with random values
  phoenix pkg [name...] [flags]   copy new pkg/ packages from the template into this project
  phoenix update [flags]          install the latest phoenix CLI (and so the latest template)
  phoenix version                 print the CLI version and the template it uses
  phoenix help                    show this help

Flags for create:
  --module <path>     Go module path (default: <name>), e.g. gitlab.com/parknparcel/<name>
  --dir <path>        directory to create the project in (default: ./<name>)
  --ref <ref>         template branch, tag or commit to download (default: %s)
  --template <path>   use a local copy of the template instead of downloading it
  --no-git            don't run "git init" in the new project

Flags for generate key (run it in the project folder):
  --env <path>        env file to fill in (default: .env, created from example.env if missing)
  --example <path>    template for a new env file (default: example.env)
  --force             also replace keys that already have a value (breaks existing tokens and encrypted data)
  --show              only print new keys, e.g. for a Kubernetes secret; no file is written

Flags for pkg (run it in the project folder):
  [name...]           only these folders of pkg/, e.g. "phoenix pkg encryption" (default: all)
  --force             also overwrite packages that differ from the template; files the template
                      does not have are kept
  --dry-run           only show what would change
  --ref <ref>         template branch, tag or commit (default: %[1]s)
  --template <path>   use a local copy of the template instead of downloading it
  --dir <path>        project folder (default: .)

Flags for update:
  --check             only report whether a newer version exists
  --version <v>       install this version instead of the latest, e.g. v0.1.1
  --direct            ask GitHub instead of the Go module proxy, which can lag a few minutes behind a new tag

Examples:
  phoenix create driver-api
  phoenix create driver-api --module gitlab.com/parknparcel/driver-api
  phoenix generate key
  phoenix pkg                     # add packages this project does not have yet
  phoenix pkg encryption --force  # bring pkg/encryption up to date
  phoenix update
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "phoenix:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stdout, usage, defaultRef())
		return nil
	}

	switch args[0] {
	case "create", "new":
		return create(ctx, args[1:], stdout, stderr)
	case "generate":
		return generateCommand(args[1:], stdout, stderr)
	case "pkg":
		return pkgCommand(ctx, args[1:], stdout, stderr)
	case "update", "upgrade", "self-update":
		return update(ctx, args[1:], stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "phoenix %s (template ref %s)\n", cliVersion(), defaultRef())
		return nil
	case "help", "--help", "-h":
		fmt.Fprintf(stdout, usage, defaultRef())
		return nil
	default:
		return fmt.Errorf("unknown command %q, run \"phoenix help\"", args[0])
	}
}

type createOptions struct {
	name     string
	module   string
	dir      string
	ref      string
	template string
	noGit    bool
}

func create(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	opts, err := parseCreateArgs(args, stderr)
	if err != nil {
		return err
	}

	if err := validateName(opts.name); err != nil {
		return err
	}
	if opts.module == "" {
		opts.module = opts.name
	}
	if err := validateModule(opts.module); err != nil {
		return err
	}
	if opts.dir == "" {
		opts.dir = opts.name
	}
	if err := ensureEmptyDir(opts.dir); err != nil {
		return err
	}

	src, cleanup, err := fetchTemplate(ctx, opts.ref, opts.template, stdout)
	if err != nil {
		return err
	}
	defer cleanup()

	fmt.Fprintf(stdout, "Creating %s (module %s) in %s...\n", opts.name, opts.module, opts.dir)
	if err := generate(src, opts.dir, project{Name: opts.name, Module: opts.module}); err != nil {
		_ = os.RemoveAll(opts.dir)
		return err
	}

	if !opts.noGit {
		gitInit(ctx, opts.dir, stdout)
	}

	printNextSteps(stdout, opts)
	return nil
}

// parseCreateArgs accepts the name anywhere among the flags, so both
// "create my-app --module x" and "create --module x my-app" work.
func parseCreateArgs(args []string, stderr io.Writer) (createOptions, error) {
	var opts createOptions
	fs := flag.NewFlagSet("create", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.name, "name", "", "project name")
	fs.StringVar(&opts.module, "module", "", "Go module path")
	fs.StringVar(&opts.dir, "dir", "", "target directory")
	fs.StringVar(&opts.ref, "ref", "", "template branch, tag or commit")
	fs.StringVar(&opts.template, "template", "", "local template directory")
	fs.BoolVar(&opts.noGit, "no-git", false, "skip git init")

	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return opts, err
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}

	switch {
	case len(positional) > 1:
		return opts, fmt.Errorf("expected one project name, got %s", strings.Join(positional, ", "))
	case len(positional) == 1 && opts.name != "" && opts.name != positional[0]:
		return opts, fmt.Errorf("project name given twice: %q and --name %q", positional[0], opts.name)
	case len(positional) == 1:
		opts.name = positional[0]
	case opts.name == "":
		return opts, errors.New("missing project name, e.g. \"phoenix create my-service\"")
	}
	return opts, nil
}

func ensureEmptyDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s already exists and is not empty", dir)
	}
	return nil
}

// gitInit initialises a repository when git is installed. Failing here is not fatal:
// the project is already written.
func gitInit(ctx context.Context, dir string, stdout io.Writer) {
	if _, err := exec.LookPath("git"); err != nil {
		fmt.Fprintln(stdout, "git not found, skipping git init")
		return
	}
	cmd := exec.CommandContext(ctx, "git", "init", "--quiet")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(stdout, "git init failed (%v), skipping\n", err)
	}
}

func printNextSteps(w io.Writer, opts createOptions) {
	dir := opts.dir
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	fmt.Fprintf(w, `
Created %s in %s

Next steps:
  cd %s
  phoenix generate key       # creates .env with random JWT_KEY and ENCRYPTION_KEY; then set MYSQL_*
  go test ./...
  go run ./src/cmd/application
`, opts.name, dir, opts.dir)
}
