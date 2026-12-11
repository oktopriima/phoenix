package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTree writes files (path -> content) under dir.
func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// pkgFixture is a small template with three packages, where database imports logger,
// and a project created from an older version of it.
func pkgFixture(t *testing.T, project map[string]string) (tmpl, proj string) {
	t.Helper()
	tmpl, proj = t.TempDir(), t.TempDir()
	writeTree(t, tmpl, map[string]string{
		"go.mod":                     "module github.com/oktopriima/phoenix\n",
		"pkg/logger/logger.go":       "package logger\n\nconst App = \"phoenix\"\n",
		"pkg/database/database.go":   "package database\n\nimport (\n\t\"github.com/oktopriima/phoenix/pkg/logger\"\n\t\"github.com/redis/go-redis/v9\"\n)\n\nvar _ = logger.App\nvar _ = redis.Nil\n",
		"pkg/encryption/enc.go":      "package encryption\n",
		"pkg/encryption/enc_test.go": "package encryption\n",
		"pkg/encryption/.DS_Store":   "junk",
	})
	writeTree(t, proj, map[string]string{"go.mod": "module gitlab.com/parknparcel/sage\n"})
	writeTree(t, proj, project)
	return tmpl, proj
}

func runPkg(t *testing.T, tmpl, proj string, args ...string) (string, error) {
	t.Helper()
	var stdout bytes.Buffer
	args = append([]string{"pkg", "--template", tmpl, "--dir", proj}, args...)
	err := run(t.Context(), args, &stdout, &bytes.Buffer{})
	return stdout.String(), err
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestPkgAddsOnlyMissingPackages(t *testing.T) {
	tmpl, proj := pkgFixture(t, map[string]string{
		"pkg/logger/logger.go": "package logger\n\nconst App = \"customised\"\n",
	})

	out, err := runPkg(t, tmpl, proj)
	if err != nil {
		t.Fatal(err)
	}

	// new packages are added, renamed for the project
	if got := read(t, filepath.Join(proj, "pkg/database/database.go")); !strings.Contains(got, `"gitlab.com/parknparcel/sage/pkg/logger"`) {
		t.Fatalf("module not renamed:\n%s", got)
	}
	if !exists(filepath.Join(proj, "pkg/encryption/enc.go")) || !exists(filepath.Join(proj, "pkg/encryption/enc_test.go")) {
		t.Fatal("encryption was not added with its test")
	}
	if exists(filepath.Join(proj, "pkg/encryption/.DS_Store")) {
		t.Fatal(".DS_Store was copied")
	}

	// a package the project already has is not touched without --force
	if got := read(t, filepath.Join(proj, "pkg/logger/logger.go")); !strings.Contains(got, "customised") {
		t.Fatal("logger was overwritten")
	}
	if !strings.Contains(out, `"phoenix pkg logger --force"`) || !strings.Contains(out, "go mod tidy") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestPkgByFolderAndDependencies(t *testing.T) {
	tmpl, proj := pkgFixture(t, nil)

	out, err := runPkg(t, tmpl, proj, "database")
	if err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(proj, "pkg/database/database.go")) {
		t.Fatal("database not added")
	}
	// database imports logger, which the project does not have
	if !exists(filepath.Join(proj, "pkg/logger/logger.go")) || !strings.Contains(out, "needed by pkg/database") {
		t.Fatalf("logger not added as a dependency:\n%s", out)
	}
	if exists(filepath.Join(proj, "pkg/encryption")) {
		t.Fatal("encryption was added although only database was asked for")
	}
	// the name is replaced like phoenix create does
	if got := read(t, filepath.Join(proj, "pkg/logger/logger.go")); !strings.Contains(got, `"sage"`) {
		t.Fatalf("name not replaced:\n%s", got)
	}
}

func TestPkgForceOverwritesAndKeepsLocalFiles(t *testing.T) {
	tmpl, proj := pkgFixture(t, map[string]string{
		"pkg/logger/logger.go": "package logger\n\nconst App = \"customised\"\n",
		"pkg/logger/extra.go":  "package logger\n",
	})

	out, err := runPkg(t, tmpl, proj, "logger", "--force")
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(proj, "pkg/logger/logger.go")); !strings.Contains(got, `"sage"`) {
		t.Fatalf("logger not overwritten:\n%s", got)
	}
	if !exists(filepath.Join(proj, "pkg/logger/extra.go")) || !strings.Contains(out, "kept files the template does not have: extra.go") {
		t.Fatalf("local file not kept or not reported:\n%s", out)
	}
	if exists(filepath.Join(proj, "pkg/encryption")) {
		t.Fatal("--force with a name touched other packages")
	}
}

func TestPkgForceAll(t *testing.T) {
	tmpl, proj := pkgFixture(t, map[string]string{
		"pkg/logger/logger.go": "package logger\n\nconst App = \"customised\"\n",
	})

	if _, err := runPkg(t, tmpl, proj, "--force"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"pkg/logger/logger.go", "pkg/database/database.go", "pkg/encryption/enc.go"} {
		if !exists(filepath.Join(proj, f)) {
			t.Fatalf("%s missing", f)
		}
	}
	if strings.Contains(read(t, filepath.Join(proj, "pkg/logger/logger.go")), "customised") {
		t.Fatal("logger not overwritten")
	}
}

func TestPkgIgnoresFormattingOnlyDifferences(t *testing.T) {
	// same code as the template, imports in the order older projects have them
	tmpl, proj := pkgFixture(t, map[string]string{
		"pkg/logger/logger.go":       "package logger\n\nconst App = \"sage\"\n",
		"pkg/database/database.go":   "package database\n\nimport (\n\t\"gitlab.com/parknparcel/sage/pkg/logger\"\n\t\"github.com/redis/go-redis/v9\"\n)\n\nvar _ = logger.App\nvar _ = redis.Nil\n",
		"pkg/encryption/enc.go":      "package encryption\n",
		"pkg/encryption/enc_test.go": "package encryption\n",
	})

	out, err := runPkg(t, tmpl, proj)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Every package is up to date.") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestPkgDryRunWritesNothing(t *testing.T) {
	tmpl, proj := pkgFixture(t, nil)

	out, err := runPkg(t, tmpl, proj, "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(proj, "pkg")) {
		t.Fatal("dry run wrote files")
	}
	if !strings.Contains(out, "would be added") || !strings.Contains(out, "Dry run") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestPkgErrors(t *testing.T) {
	tmpl, proj := pkgFixture(t, nil)

	if _, err := runPkg(t, tmpl, proj, "nope"); err == nil || !strings.Contains(err.Error(), "has: database, encryption, logger") {
		t.Fatalf("unknown package: %v", err)
	}
	if _, err := runPkg(t, tmpl, proj, "../etc"); err == nil || !strings.Contains(err.Error(), "invalid package") {
		t.Fatalf("path: %v", err)
	}
	if _, err := runPkg(t, tmpl, t.TempDir()); err == nil || !strings.Contains(err.Error(), "no go.mod") {
		t.Fatalf("outside a project: %v", err)
	}
	if _, err := runPkg(t, tmpl, tmpl); err == nil || !strings.Contains(err.Error(), "template itself") {
		t.Fatalf("in the template: %v", err)
	}
}

func TestParsePkgArgs(t *testing.T) {
	opts, err := parsePkgArgs([]string{"encryption", "--force", "pkg/cache/", "encryption"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.force || strings.Join(opts.names, ",") != "encryption,cache" {
		t.Fatalf("got %+v", opts)
	}
}

// TestPkgRestoresARealPackage removes pkg/encryption from a project created from this
// repository and brings it back, as for a project made before the package existed.
func TestPkgRestoresARealPackage(t *testing.T) {
	proj := createFromRepo(t, "sage", "--module", "gitlab.com/parknparcel/sage")
	want := read(t, filepath.Join(proj, "pkg/encryption/encryption.go"))
	if err := os.RemoveAll(filepath.Join(proj, "pkg/encryption")); err != nil {
		t.Fatal(err)
	}

	out, err := runPkg(t, repoRoot, proj)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(proj, "pkg/encryption/encryption.go")); got != want {
		t.Fatal("restored file differs from what create writes")
	}
	if strings.Contains(out, "differs") {
		t.Fatalf("a fresh project should match the template:\n%s", out)
	}
}
