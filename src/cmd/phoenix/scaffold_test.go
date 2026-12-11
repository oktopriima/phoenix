package main

import (
	"bytes"
	"context"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repoRoot is the Phoenix repository, which is the template the CLI copies.
const repoRoot = "../../.."

func createFromRepo(t *testing.T, args ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "out")
	var stdout, stderr bytes.Buffer
	args = append([]string{"create"}, append(args, "--template", repoRoot, "--dir", dir, "--no-git")...)
	if err := run(context.Background(), args, &stdout, &stderr); err != nil {
		t.Fatalf("create: %v\n%s", err, stderr.String())
	}
	return dir
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCreateRenamesTheProject(t *testing.T) {
	dir := createFromRepo(t, "driver-api", "--module", "gitlab.com/parknparcel/driver-api")

	if got := read(t, filepath.Join(dir, "go.mod")); !strings.HasPrefix(got, "module gitlab.com/parknparcel/driver-api\n") {
		t.Fatalf("go.mod: %q", strings.SplitN(got, "\n", 2)[0])
	}
	if got := read(t, filepath.Join(dir, "src/cmd/application/main.go")); !strings.Contains(got, `"gitlab.com/parknparcel/driver-api/src/cmd/bootstrap"`) {
		t.Fatal("imports were not renamed")
	}
	if got := read(t, filepath.Join(dir, "Dockerfile")); !strings.Contains(got, "/out/driver-api") {
		t.Fatal("Dockerfile binary was not renamed")
	}
	if got := read(t, filepath.Join(dir, ".gitlab-ci.yml")); !strings.Contains(got, "IMAGE_NAME: driver-api") ||
		!strings.Contains(got, "deployment/driver-api") {
		t.Fatal(".gitlab-ci.yml was not renamed")
	}
	if got := read(t, filepath.Join(dir, "example.env")); !strings.Contains(got, "APP_NAME=driver-api") {
		t.Fatal("example.env was not renamed")
	}

	readme := read(t, filepath.Join(dir, "readme.md"))
	if !strings.HasPrefix(readme, "# DRIVER-API\n") {
		t.Fatalf("readme title: %q", strings.SplitN(readme, "\n", 2)[0])
	}
	for _, gone := range []string{"phoenix:template", "Why \"", "go install"} {
		if strings.Contains(readme, gone) {
			t.Fatalf("readme still contains template-only text %q", gone)
		}
	}

	// nothing of the template's identity is left, apart from the thor library it depends on
	// and the CLI command the docs tell you to run
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == "go.sum" {
			return err
		}
		s := strings.ToLower(strings.ReplaceAll(read(t, path), cliCommand, ""))
		if strings.Contains(s, "phoenix") {
			t.Errorf("%s still mentions phoenix", path)
		}
		return nil
	})
}

func TestCreateSkipsTheCLIAndLocalFiles(t *testing.T) {
	dir := createFromRepo(t, "billing")

	for _, rel := range []string{"src/cmd/phoenix", ".git", ".idea", "vendor", "log", ".env"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err == nil {
			t.Errorf("%s should not be copied", rel)
		}
	}
	for _, rel := range []string{"example.env", ".gitignore", ".dockerignore", "src/cmd/application/main.go"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("%s should be copied: %v", rel, err)
		}
	}
	if got := read(t, filepath.Join(dir, "go.mod")); !strings.HasPrefix(got, "module billing\n") {
		t.Fatalf("default module should be the name, got %q", strings.SplitN(got, "\n", 2)[0])
	}
}

func TestNameContainingPhoenixIsNotReplacedTwice(t *testing.T) {
	got := string(rename("Dockerfile", []byte("phoenix PHOENIX Phoenix github.com/oktopriima/phoenix/pkg"),
		project{Name: "phoenix-api", Module: "example.com/phoenix-api"}))
	want := "phoenix-api PHOENIX-API phoenix-api example.com/phoenix-api/pkg"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenameSortsImports(t *testing.T) {
	src := "package x\n\nimport (\n\t\"github.com/oktopriima/phoenix/pkg/config\"\n\t\"github.com/redis/go-redis/v9\"\n)\n"
	got := string(rename("x.go", []byte(src), project{Name: "driver-api", Module: "gitlab.com/parknparcel/driver-api"}))
	want := "package x\n\nimport (\n\t\"github.com/redis/go-redis/v9\"\n\t\"gitlab.com/parknparcel/driver-api/pkg/config\"\n)\n"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRenameKeepsGoThatDoesNotParse(t *testing.T) {
	src := "package x\n\nfunc {\n"
	if got := string(rename("x.go", []byte(src), project{Name: "a-api", Module: "a-api"})); got != src {
		t.Fatalf("got %q", got)
	}
}

// TestGeneratedProjectIsGofmtClean uses a gitlab.com module, which sorts differently from the
// template's github.com module, so every moved import must be put back in order.
func TestGeneratedProjectIsGofmtClean(t *testing.T) {
	dir := createFromRepo(t, "driver-api", "--module", "gitlab.com/parknparcel/driver-api")

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		src := read(t, path)
		formatted, err := format.Source([]byte(src))
		if err != nil {
			return err
		}
		if string(formatted) != src {
			t.Errorf("%s is not gofmt-formatted", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestGeneratedProjectBuildsAndPasses runs go vet and go test in a generated project.
func TestGeneratedProjectBuildsAndPasses(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a whole project")
	}
	dir := createFromRepo(t, "smoke-api", "--module", "example.com/smoke-api")

	for _, args := range [][]string{{"vet", "./..."}, {"test", "./..."}} {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s in the generated project failed: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
}

func TestCreateRefusesANonEmptyDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := run(context.Background(), []string{"create", "x-api", "--template", repoRoot, "--dir", dir, "--no-git"},
		&bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Fatal("existing files must be left alone")
	}
}
