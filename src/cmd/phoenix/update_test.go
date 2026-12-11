package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGo replaces the go command. latest is what "go list" reports; installs records every
// "go install" argument; gobin is what "go env GOBIN" reports.
type fakeGo struct {
	latest   string
	listErr  error
	gobin    string
	installs []string
	envs     [][]string
}

func useFakeGo(t *testing.T, current string, f *fakeGo) {
	t.Helper()
	oldRun, oldVersion := runGo, version
	t.Cleanup(func() { runGo, version = oldRun, oldVersion })
	version = current

	runGo = func(_ context.Context, env []string, stdout, stderr io.Writer, args ...string) error {
		f.envs = append(f.envs, env)
		switch args[0] {
		case "list":
			if f.listErr != nil {
				fmt.Fprintln(stderr, "proxy said no")
				return f.listErr
			}
			fmt.Fprintln(stdout, f.latest)
		case "install":
			f.installs = append(f.installs, args[1])
		case "env":
			fmt.Fprintf(stdout, "%s\n/go\n", f.gobin)
		default:
			t.Fatalf("unexpected go %v", args)
		}
		return nil
	}
}

func runUpdate(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var stdout bytes.Buffer
	err := run(t.Context(), append([]string{"update"}, args...), &stdout, &bytes.Buffer{})
	return stdout.String(), err
}

func exeDir(t *testing.T) string {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(exe)
}

func TestUpdateInstallsANewerVersion(t *testing.T) {
	f := &fakeGo{latest: "v0.2.0", gobin: exeDir(t)}
	useFakeGo(t, "v0.1.1", f)

	out, err := runUpdate(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.installs) != 1 || f.installs[0] != "github.com/oktopriima/phoenix/src/cmd/phoenix@v0.2.0" {
		t.Fatalf("installs: %v", f.installs)
	}
	if !strings.Contains(out, "v0.1.1 -> v0.2.0") || strings.Contains(out, "Note:") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestUpdateDoesNothingWhenUpToDate(t *testing.T) {
	f := &fakeGo{latest: "v0.1.1"}
	useFakeGo(t, "v0.1.1", f)

	out, err := runUpdate(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.installs) != 0 || !strings.Contains(out, "up to date") {
		t.Fatalf("installs %v, output:\n%s", f.installs, out)
	}
}

// The proxy can still report the previous tag right after a release; that must not downgrade.
func TestUpdateNeverDowngradesToAStaleLatest(t *testing.T) {
	f := &fakeGo{latest: "v0.1.0"}
	useFakeGo(t, "v0.1.1", f)

	out, err := runUpdate(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.installs) != 0 || !strings.Contains(out, "--direct") {
		t.Fatalf("installs %v, output:\n%s", f.installs, out)
	}
}

func TestUpdateCheckOnlyReports(t *testing.T) {
	f := &fakeGo{latest: "v0.2.0"}
	useFakeGo(t, "v0.1.1", f)

	out, err := runUpdate(t, "--check")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.installs) != 0 || !strings.Contains(out, "v0.2.0 is available") {
		t.Fatalf("installs %v, output:\n%s", f.installs, out)
	}
}

func TestUpdateToAGivenVersion(t *testing.T) {
	f := &fakeGo{latest: "v9.9.9", gobin: exeDir(t)}
	useFakeGo(t, "v0.1.1", f)

	if _, err := runUpdate(t, "--version", "v0.1.0"); err != nil {
		t.Fatal(err)
	}
	if len(f.installs) != 1 || !strings.HasSuffix(f.installs[0], "@v0.1.0") {
		t.Fatalf("installs: %v", f.installs)
	}
}

func TestUpdateDirectSkipsTheProxy(t *testing.T) {
	f := &fakeGo{latest: "v0.2.0", gobin: exeDir(t)}
	useFakeGo(t, "v0.1.1", f)

	if _, err := runUpdate(t, "--direct"); err != nil {
		t.Fatal(err)
	}
	for _, env := range f.envs {
		if len(env) != 1 || env[0] != "GOPROXY=direct" {
			t.Fatalf("env: %v", f.envs)
		}
	}
}

func TestUpdateFromALocalBuildInstallsLatest(t *testing.T) {
	f := &fakeGo{latest: "v0.1.1", gobin: exeDir(t)}
	useFakeGo(t, "devel", f)

	if _, err := runUpdate(t); err != nil {
		t.Fatal(err)
	}
	if len(f.installs) != 1 {
		t.Fatalf("installs: %v", f.installs)
	}
}

func TestUpdateReportsWhenTheLatestVersionIsUnknown(t *testing.T) {
	f := &fakeGo{listErr: errors.New("exit status 1")}
	useFakeGo(t, "v0.1.1", f)

	_, err := runUpdate(t)
	if err == nil || !strings.Contains(err.Error(), "proxy said no") {
		t.Fatalf("got %v", err)
	}
}

func TestUpdateWarnsWhenInstalledToAnotherFolder(t *testing.T) {
	f := &fakeGo{latest: "v0.2.0", gobin: "/somewhere/else/bin"}
	useFakeGo(t, "v0.1.1", f)

	out, err := runUpdate(t)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "the new version is in /somewhere/else/bin") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"v0.1.1", "v0.1.0", 1, true},
		{"v0.1.0", "v0.1.1", -1, true},
		{"v0.10.0", "v0.9.0", 1, true},
		{"v1.0.0", "v1.0.0", 0, true},
		{"v1.0.0", "v1.0.0-rc.1", 1, true},
		{"v0.1.2-0.20261211033314-abcdef123456", "v0.1.1", 1, true},
		{"v0.1.2-0.20261211033314-abcdef123456", "v0.1.2", -1, true},
		{"v0.1.2-0.20261212000000-aaaaaaaaaaaa", "v0.1.2-0.20261211000000-bbbbbbbbbbbb", 1, true},
		{"v0.1.1+dirty", "v0.1.1", 0, true},
		{"v0.1.1", "devel", 0, false},
	}
	for _, tt := range tests {
		got, ok := compareVersions(tt.a, tt.b)
		if got != tt.want || ok != tt.ok {
			t.Errorf("compareVersions(%q, %q) = %d, %v; want %d, %v", tt.a, tt.b, got, ok, tt.want, tt.ok)
		}
	}
}
