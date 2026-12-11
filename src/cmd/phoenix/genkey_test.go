package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var hexKey = regexp.MustCompile(`^[0-9a-f]{64}$`)

// inProject writes the given files into a temp dir and runs "phoenix generate key" there.
func inProject(t *testing.T, files map[string]string, args ...string) (dir, out string, err error) {
	t.Helper()
	dir = t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)

	var stdout bytes.Buffer
	err = run(t.Context(), append([]string{"generate", "key"}, args...), &stdout, &bytes.Buffer{})
	return dir, stdout.String(), err
}

func envValues(t *testing.T, path string) map[string]string {
	t.Helper()
	values := map[string]string{}
	for _, line := range strings.Split(read(t, path), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			values[strings.TrimPrefix(k, "export ")] = v
		}
	}
	return values
}

const exampleEnv = "APP_NAME=demo\n# use a long random value\nJWT_KEY=\nJWT_ISSUER=demo\n\nENCRYPTION_KEY=\nLOG_DIRECTORY=log\n"

func TestGenerateKeyCreatesEnvFromExample(t *testing.T) {
	dir, out, err := inProject(t, map[string]string{"example.env": exampleEnv})
	if err != nil {
		t.Fatal(err)
	}
	env := filepath.Join(dir, ".env")

	got := envValues(t, env)
	if !hexKey.MatchString(got["JWT_KEY"]) || !hexKey.MatchString(got["ENCRYPTION_KEY"]) {
		t.Fatalf("keys not generated: %q", read(t, env))
	}
	if got["JWT_KEY"] == got["ENCRYPTION_KEY"] {
		t.Fatal("both keys are the same")
	}

	// everything else is copied as it is
	want := strings.NewReplacer("JWT_KEY=\n", "JWT_KEY="+got["JWT_KEY"]+"\n",
		"ENCRYPTION_KEY=\n", "ENCRYPTION_KEY="+got["ENCRYPTION_KEY"]+"\n").Replace(exampleEnv)
	if read(t, env) != want {
		t.Fatalf("got\n%s\nwant\n%s", read(t, env), want)
	}
	if read(t, filepath.Join(dir, "example.env")) != exampleEnv {
		t.Fatal("example.env was changed")
	}

	info, _ := os.Stat(env)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("new .env has mode %v, want 0600", info.Mode().Perm())
	}
	if !strings.Contains(out, "Created .env from example.env") || strings.Contains(out, got["JWT_KEY"]) {
		t.Fatalf("output should report the new file and never print the keys:\n%s", out)
	}
}

func TestGenerateKeyKeepsValuesThatAreSet(t *testing.T) {
	env := "JWT_KEY=keep-me\nENCRYPTION_KEY=\n"
	dir, out, err := inProject(t, map[string]string{".env": env})
	if err != nil {
		t.Fatal(err)
	}

	got := envValues(t, filepath.Join(dir, ".env"))
	if got["JWT_KEY"] != "keep-me" || !hexKey.MatchString(got["ENCRYPTION_KEY"]) {
		t.Fatalf("got %v", got)
	}
	if !strings.Contains(out, "kept") {
		t.Fatalf("output: %s", out)
	}
}

func TestGenerateKeyForceReplacesAndWarns(t *testing.T) {
	dir, out, err := inProject(t, map[string]string{".env": "JWT_KEY=old\nENCRYPTION_KEY=old\n"}, "--force")
	if err != nil {
		t.Fatal(err)
	}

	got := envValues(t, filepath.Join(dir, ".env"))
	if !hexKey.MatchString(got["JWT_KEY"]) || !hexKey.MatchString(got["ENCRYPTION_KEY"]) {
		t.Fatalf("got %v", got)
	}
	if !strings.Contains(out, "can no longer be decrypted") {
		t.Fatalf("no warning for ENCRYPTION_KEY:\n%s", out)
	}
}

func TestGenerateKeyAppendsMissingKeys(t *testing.T) {
	// an older project whose .env has no ENCRYPTION_KEY line and no final newline
	dir, _, err := inProject(t, map[string]string{".env": "APP_NAME=demo\nJWT_KEY=set"})
	if err != nil {
		t.Fatal(err)
	}

	content := read(t, filepath.Join(dir, ".env"))
	if !strings.HasPrefix(content, "APP_NAME=demo\nJWT_KEY=set\nENCRYPTION_KEY=") || !strings.HasSuffix(content, "\n") {
		t.Fatalf("got %q", content)
	}
}

func TestGenerateKeyTreatsQuotedAndCommentedEmptyValuesAsEmpty(t *testing.T) {
	dir, _, err := inProject(t, map[string]string{".env": "export JWT_KEY=\"\"\nENCRYPTION_KEY= # fill me\n"})
	if err != nil {
		t.Fatal(err)
	}

	content := read(t, filepath.Join(dir, ".env"))
	got := envValues(t, filepath.Join(dir, ".env"))
	if !strings.HasPrefix(content, "export JWT_KEY=") || !hexKey.MatchString(got["JWT_KEY"]) ||
		!hexKey.MatchString(got["ENCRYPTION_KEY"]) {
		t.Fatalf("got %q", content)
	}
}

func TestGenerateKeyKeepsTheFileMode(t *testing.T) {
	dir, _, err := inProject(t, map[string]string{".env": "JWT_KEY=\n"})
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(dir, ".env"))
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode changed to %v", info.Mode().Perm())
	}
}

func TestGenerateKeyShowWritesNothing(t *testing.T) {
	dir, out, err := inProject(t, map[string]string{"example.env": exampleEnv}, "--show")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(err) {
		t.Fatal("--show created .env")
	}
	if !regexp.MustCompile(`(?m)^JWT_KEY=[0-9a-f]{64}\nENCRYPTION_KEY=[0-9a-f]{64}\n$`).MatchString(out) {
		t.Fatalf("output: %q", out)
	}
}

func TestGenerateKeyCustomEnvFile(t *testing.T) {
	dir, _, err := inProject(t, map[string]string{"example.env": exampleEnv}, "--env", ".env.staging")
	if err != nil {
		t.Fatal(err)
	}
	if !hexKey.MatchString(envValues(t, filepath.Join(dir, ".env.staging"))["JWT_KEY"]) {
		t.Fatal(".env.staging not filled")
	}
}

func TestGenerateKeyOutsideAProject(t *testing.T) {
	_, _, err := inProject(t, nil)
	if err == nil || !strings.Contains(err.Error(), "neither .env nor example.env exists") {
		t.Fatalf("got %v", err)
	}
}

func TestGenerateUnknownTarget(t *testing.T) {
	for _, args := range [][]string{{"generate"}, {"generate", "secret"}} {
		if err := run(t.Context(), args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil ||
			!strings.Contains(err.Error(), "phoenix generate key") {
			t.Fatalf("%v: got %v", args, err)
		}
	}
}

func TestRenameKeepsTheCLICommand(t *testing.T) {
	got := string(rename("readme.md", []byte("run `phoenix generate key` in phoenix"), project{Name: "driver-api", Module: "x/driver-api"}))
	if got != "run `phoenix generate key` in driver-api" {
		t.Fatalf("got %q", got)
	}
}
