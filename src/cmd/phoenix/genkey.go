package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// generatedKeys are the secrets "phoenix generate key" fills in. Each gets 32 random bytes,
// hex-encoded (64 characters), which satisfies JWT signing and pkg/encryption's minimum length.
var generatedKeys = []string{"JWT_KEY", "ENCRYPTION_KEY"}

// keyWarnings explains what replacing a key that is already set breaks.
var keyWarnings = map[string]string{
	"JWT_KEY":        "tokens signed with the old key are no longer accepted",
	"ENCRYPTION_KEY": "values encrypted with the old key can no longer be decrypted",
}

type keyOptions struct {
	env     string
	example string
	force   bool
	show    bool
}

func generateCommand(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "key" {
		return errors.New(`unknown generate target, use "phoenix generate key"`)
	}

	var opts keyOptions
	fs := flag.NewFlagSet("generate key", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.env, "env", ".env", "env file to fill in")
	fs.StringVar(&opts.example, "example", "example.env", "template copied when the env file does not exist")
	fs.BoolVar(&opts.force, "force", false, "replace keys that already have a value")
	fs.BoolVar(&opts.show, "show", false, "print new keys instead of writing a file")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	if opts.show {
		for _, key := range generatedKeys {
			value, err := newKey()
			if err != nil {
				return err
			}
			fmt.Fprintf(stdout, "%s=%s\n", key, value)
		}
		return nil
	}
	return fillKeys(opts, stdout)
}

// fillKeys writes a new value for every key in generatedKeys that is empty or missing in the
// env file, creating the file from the example when needed. Values already set are kept unless
// opts.force is set, because replacing them breaks existing tokens and encrypted data.
func fillKeys(opts keyOptions, stdout io.Writer) error {
	content, perm, created, err := readEnvFile(opts.env, opts.example)
	if err != nil {
		return err
	}

	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	var report []string
	for _, key := range generatedKeys {
		i, prefix, current := findKey(lines, key)
		if current != "" && !opts.force {
			report = append(report, fmt.Sprintf("  %-16s kept, already set (--force replaces it)", key))
			continue
		}

		value, err := newKey()
		if err != nil {
			return err
		}
		line := prefix + key + "=" + value + "\n"

		switch {
		case i < 0:
			if n := len(lines); n > 0 && !strings.HasSuffix(lines[n-1], "\n") {
				lines[n-1] += "\n"
			}
			lines = append(lines, line)
			report = append(report, fmt.Sprintf("  %-16s added", key))
		case current != "":
			lines[i] = line
			report = append(report, fmt.Sprintf("  %-16s REPLACED: %s", key, keyWarnings[key]))
		default:
			lines[i] = line
			report = append(report, fmt.Sprintf("  %-16s generated", key))
		}
	}

	if err := writeFileAtomic(opts.env, []byte(strings.Join(lines, "")), perm); err != nil {
		return err
	}

	if created {
		fmt.Fprintf(stdout, "Created %s from %s\n", opts.env, opts.example)
	}
	fmt.Fprintf(stdout, "%s:\n%s\n", opts.env, strings.Join(report, "\n"))
	return nil
}

// readEnvFile returns the env file, or the example when the env file does not exist yet.
// A new file gets mode 0600 because it holds secrets.
func readEnvFile(env, example string) (content string, perm fs.FileMode, created bool, err error) {
	b, err := os.ReadFile(env)
	if err == nil {
		info, err := os.Stat(env)
		if err != nil {
			return "", 0, false, err
		}
		return string(b), info.Mode().Perm(), false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", 0, false, err
	}

	b, err = os.ReadFile(example)
	if errors.Is(err, fs.ErrNotExist) {
		return "", 0, false, fmt.Errorf("neither %s nor %s exists; run this in the project folder or pass --env", env, example)
	}
	if err != nil {
		return "", 0, false, err
	}
	return string(b), 0o600, true, nil
}

// findKey returns the index of the first line that assigns key, its "export " prefix if any,
// and its value without quotes or a trailing comment. It returns -1 when no line assigns key.
func findKey(lines []string, key string) (index int, prefix, value string) {
	re := regexp.MustCompile(`^(\s*(?:export\s+)?)` + regexp.QuoteMeta(key) + `\s*=(.*)$`)
	for i, line := range lines {
		m := re.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if m == nil {
			continue
		}
		return i, m[1], envValue(m[2])
	}
	return -1, "", ""
}

// envValue strips quotes, or an inline " # comment" from an unquoted value.
func envValue(raw string) string {
	v := strings.TrimSpace(raw)
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') {
		if end := strings.IndexByte(v[1:], v[0]); end >= 0 {
			return v[1 : end+1]
		}
	}
	if strings.HasPrefix(v, "#") {
		return ""
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return v
}

func newKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// writeFileAtomic replaces path in one step, so an interrupted run never leaves half a .env.
func writeFileAtomic(path string, data []byte, perm fs.FileMode) error {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved // write through a symlinked .env instead of replacing the link
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
