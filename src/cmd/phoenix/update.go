package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// cliPackage is what "go install" builds; updating reinstalls it at a newer version.
const cliPackage = templateModule + "/src/cmd/phoenix"

// runGo runs the go command outside any module, so a go.mod or go.work in the current
// folder does not change what is resolved. Tests replace it.
var runGo = func(ctx context.Context, env []string, stdout, stderr io.Writer, args ...string) error {
	if _, err := exec.LookPath("go"); err != nil {
		return errors.New("the go command is not in your PATH; phoenix updates itself with go install")
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), append([]string{"GOWORK=off"}, env...)...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd.Run()
}

type updateOptions struct {
	version string
	check   bool
	direct  bool
}

func update(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var opts updateOptions
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.version, "version", "", "install this version instead of the latest")
	fs.BoolVar(&opts.check, "check", false, "only report whether a newer version exists")
	fs.BoolVar(&opts.direct, "direct", false, "ask GitHub instead of the Go module proxy")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	var env []string
	if opts.direct {
		// The proxy can take a while to notice a new tag; direct asks the repository itself.
		env = []string{"GOPROXY=direct"}
	}

	current := cliVersion()
	target := opts.version
	if target == "" {
		latest, err := latestVersion(ctx, env)
		if err != nil {
			return err
		}
		target = latest

		if cmp, ok := compareVersions(latest, current); ok && cmp <= 0 {
			fmt.Fprintf(stdout, "phoenix %s is up to date (latest: %s)\n", current, latest)
			if cmp < 0 && !opts.direct {
				fmt.Fprintln(stdout, "The Go proxy can lag a few minutes behind a new tag; \"phoenix update --direct\" asks GitHub.")
			}
			return nil
		}
	}

	if opts.check {
		fmt.Fprintf(stdout, "phoenix %s is available (you have %s). Run \"phoenix update\" to install it.\n", target, current)
		return nil
	}

	fmt.Fprintf(stdout, "Updating phoenix %s -> %s...\n", current, target)
	if err := runGo(ctx, env, stdout, stderr, "install", cliPackage+"@"+target); err != nil {
		return fmt.Errorf("go install %s@%s: %w", cliPackage, target, err)
	}
	fmt.Fprintf(stdout, "Updated to %s. New projects now use the %s template.\n", target, target)

	warnIfInstalledElsewhere(ctx, env, stdout)
	return nil
}

// latestVersion asks the go command for the newest tagged version of the CLI.
func latestVersion(ctx context.Context, env []string) (string, error) {
	var out, errOut bytes.Buffer
	err := runGo(ctx, env, &out, &errOut, "list", "-m", "-f", "{{.Version}}", templateModule+"@latest")
	if err != nil {
		return "", fmt.Errorf("could not find the latest version: %w\n%s", err, strings.TrimSpace(errOut.String()))
	}
	v := strings.TrimSpace(out.String())
	if v == "" {
		return "", errors.New("could not find the latest version: go list returned nothing")
	}
	return v, nil
}

// warnIfInstalledElsewhere tells the user when go install wrote the binary to another folder
// than the phoenix they ran, e.g. after switching Go versions with gvm: their PATH would
// still find the old one.
func warnIfInstalledElsewhere(ctx context.Context, env []string, stdout io.Writer) {
	var out bytes.Buffer
	if err := runGo(ctx, env, &out, io.Discard, "env", "GOBIN", "GOPATH"); err != nil {
		return
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		return
	}
	bin := strings.TrimSpace(lines[0])
	if bin == "" {
		gopath := strings.TrimSpace(lines[1])
		gopath, _, _ = strings.Cut(gopath, string(os.PathListSeparator))
		bin = filepath.Join(gopath, "bin")
	}

	exe, err := os.Executable()
	if err != nil {
		return
	}
	if sameDir(filepath.Dir(exe), bin) {
		return
	}
	fmt.Fprintf(stdout, "\nNote: the new version is in %s, but you ran phoenix from %s.\n"+
		"Put %s first in your PATH, or remove the old binary.\n", bin, filepath.Dir(exe), bin)
}

func sameDir(a, b string) bool {
	if ra, err := filepath.EvalSymlinks(a); err == nil {
		a = ra
	}
	if rb, err := filepath.EvalSymlinks(b); err == nil {
		b = rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

var semverRe = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)

// compareVersions compares two Go module versions such as v0.1.1 or a pseudo-version
// v0.1.2-0.20261211033314-abcdef123456. ok is false when either is not a version (e.g. "devel").
// Pre-releases sort before their release; two pre-releases of the same version compare as
// strings, which orders pseudo-versions by their timestamp.
func compareVersions(a, b string) (cmp int, ok bool) {
	ma, mb := semverRe.FindStringSubmatch(a), semverRe.FindStringSubmatch(b)
	if ma == nil || mb == nil {
		return 0, false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(ma[i])
		y, _ := strconv.Atoi(mb[i])
		if x != y {
			if x < y {
				return -1, true
			}
			return 1, true
		}
	}
	switch pa, pb := ma[4], mb[4]; {
	case pa == pb:
		return 0, true
	case pa == "":
		return 1, true
	case pb == "":
		return -1, true
	default:
		return strings.Compare(pa, pb), true
	}
}
