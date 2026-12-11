package main

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// project is what the new project is called.
type project struct {
	Name   string // e.g. driver-api: Docker image, Kubernetes deployment, APP_NAME
	Module string // e.g. gitlab.com/parknparcel/driver-api
}

var (
	validName   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,48}[a-z0-9]$`)
	validModule = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~/-]*[A-Za-z0-9]$`)

	// Blocks between these markers only make sense in the Phoenix repository itself
	// (what Phoenix is, how to use the CLI) and are removed from new projects.
	templateBlock = regexp.MustCompile(`(?s)<!-- phoenix:template:start -->.*?<!-- phoenix:template:end -->\n?`)

	// templateWord matches the template's name in any of its spellings, so it is replaced in one pass.
	templateWord = regexp.MustCompile(`\b(phoenix|Phoenix|PHOENIX)\b`)
)

// modulePlaceholder stands in for the module path while the name is replaced,
// so a name that contains "phoenix" (e.g. phoenix-api) is not replaced twice.
const modulePlaceholder = "\x00PHOENIX_MODULE\x00"

// cliCommand is how docs in a new project call the CLI. It must keep its name.
const (
	cliCommand            = "phoenix generate key"
	cliCommandPlaceholder = "\x00PHOENIX_CLI\x00"
)

func validateName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid project name %q: use 2-50 lowercase letters, digits and dashes, starting with a letter (it becomes the Docker image and Kubernetes deployment name)", name)
	}
	return nil
}

func validateModule(module string) error {
	if !validModule.MatchString(module) || strings.Contains(module, "//") {
		return fmt.Errorf("invalid module path %q, e.g. gitlab.com/parknparcel/my-service", module)
	}
	return nil
}

// skipped returns true for paths that are not copied into a new project:
// the CLI itself, VCS and IDE folders, build output, logs and local env files.
func skipped(rel string, d fs.DirEntry) bool {
	base := d.Name()
	if d.IsDir() {
		switch rel {
		case ".git", ".idea", ".vscode", "vendor", "log", "bin", "src/cmd/phoenix":
			return true
		}
		return false
	}
	switch {
	case base == ".DS_Store", base == "coverage.out", base == "go.work", base == "go.work.sum":
		return true
	case base == ".env", strings.HasPrefix(base, ".env."):
		return true
	}
	return false
}

// generate copies the template in src to dst, renaming it to p.
func generate(src, dst string, p project) error {
	if _, err := os.Stat(filepath.Join(src, "go.mod")); err != nil {
		return fmt.Errorf("%s does not look like the Phoenix template (no go.mod)", src)
	}

	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}

		if skipped(rel, d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		target := filepath.Join(dst, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil // symlinks and special files
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, rename(rel, content, p), info.Mode().Perm())
	})
}

// rename rewrites the template's module path and name in one file.
// Binary files and go.sum are copied unchanged.
func rename(rel string, content []byte, p project) []byte {
	if bytes.IndexByte(content, 0) >= 0 || strings.HasSuffix(rel, "go.sum") {
		return content
	}

	s := string(content)
	if strings.HasSuffix(rel, ".md") {
		s = templateBlock.ReplaceAllString(s, "")
	}

	s = strings.ReplaceAll(s, templateModule, modulePlaceholder)
	s = strings.ReplaceAll(s, cliCommand, cliCommandPlaceholder)
	s = templateWord.ReplaceAllStringFunc(s, func(word string) string {
		if word == strings.ToUpper(templateName) {
			return strings.ToUpper(p.Name)
		}
		return p.Name
	})
	s = strings.ReplaceAll(s, modulePlaceholder, p.Module)
	s = strings.ReplaceAll(s, cliCommandPlaceholder, cliCommand)

	if strings.HasSuffix(rel, ".go") {
		return gofmt([]byte(s))
	}
	return []byte(s)
}

// gofmt formats a Go file the way gofmt does. Renaming the module can put an import out
// of order (gitlab.com/... sorts before github.com/redis/...), which gofmt reports.
// A file that does not parse is returned as it is; go build will point at it.
func gofmt(src []byte) []byte {
	formatted, err := format.Source(src)
	if err != nil {
		return src
	}
	return formatted
}
