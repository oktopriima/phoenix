package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

type pkgOptions struct {
	dir      string
	ref      string
	template string
	force    bool
	dryRun   bool
	names    []string
}

// pkgStatus is how a template package compares with the project's copy.
type pkgStatus int

const (
	pkgNew       pkgStatus = iota // the project does not have it
	pkgUpToDate                   // every template file is identical
	pkgDifferent                  // at least one file is missing or different
)

// pkgPlan is one pkg/<name> folder of the template, renamed for the project.
type pkgPlan struct {
	name      string
	files     map[string][]byte // path inside pkg/<name> -> content for this project
	modes     map[string]fs.FileMode
	status    pkgStatus
	changed   []string // files that are new or different in the project
	localOnly []string // files only the project has; never deleted
	neededBy  string   // set when added because another package imports it
}

var moduleLine = regexp.MustCompile(`(?m)^module\s+(\S+)`)

func pkgCommand(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	opts, err := parsePkgArgs(args, stderr)
	if err != nil {
		return err
	}

	module, err := projectModule(opts.dir)
	if err != nil {
		return err
	}
	p := project{Name: path.Base(module), Module: module}

	src, cleanup, err := fetchTemplate(ctx, opts.ref, opts.template, stdout)
	if err != nil {
		return err
	}
	defer cleanup()

	available, err := templatePackages(src)
	if err != nil {
		return err
	}
	selected := available
	if len(opts.names) > 0 {
		for _, name := range opts.names {
			if !slices.Contains(available, name) {
				return fmt.Errorf("the template has no pkg/%s; it has: %s", name, strings.Join(available, ", "))
			}
		}
		selected = opts.names
	}

	plans := map[string]*pkgPlan{}
	for _, name := range selected {
		if plans[name], err = planPackage(src, opts.dir, name, p); err != nil {
			return err
		}
	}
	if err := addMissingDependencies(plans, src, opts.dir, p); err != nil {
		return err
	}

	return applyPlans(plans, opts, stdout)
}

// parsePkgArgs accepts package names anywhere among the flags.
func parsePkgArgs(args []string, stderr io.Writer) (pkgOptions, error) {
	var opts pkgOptions
	fs := flag.NewFlagSet("pkg", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.dir, "dir", ".", "project folder")
	fs.StringVar(&opts.ref, "ref", "", "template branch, tag or commit")
	fs.StringVar(&opts.template, "template", "", "local template directory")
	fs.BoolVar(&opts.force, "force", false, "overwrite packages that differ from the template")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "only show what would change")

	for {
		if err := fs.Parse(args); err != nil {
			return opts, err
		}
		if fs.NArg() == 0 {
			break
		}
		name := strings.TrimSuffix(strings.TrimPrefix(fs.Arg(0), "pkg/"), "/")
		if name == "" || strings.ContainsAny(name, `/\.`) {
			return opts, fmt.Errorf("invalid package %q: give a folder name under pkg/, e.g. encryption", fs.Arg(0))
		}
		if !slices.Contains(opts.names, name) {
			opts.names = append(opts.names, name)
		}
		args = fs.Args()[1:]
	}
	return opts, nil
}

// projectModule reads the module path of the project in dir.
func projectModule(dir string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("no go.mod in %s: run this in the project folder or pass --dir", dir)
	}
	if err != nil {
		return "", err
	}
	m := moduleLine.FindSubmatch(b)
	if m == nil {
		return "", fmt.Errorf("%s/go.mod has no module line", dir)
	}
	module := string(m[1])
	if module == templateModule {
		return "", errors.New("this is the Phoenix template itself; run this in a project created from it")
	}
	return module, nil
}

// fetchTemplate returns a folder holding the template: the local copy when given,
// otherwise a download of ref (default: the template matching this CLI).
func fetchTemplate(ctx context.Context, ref, local string, stdout io.Writer) (dir string, cleanup func(), err error) {
	if local != "" {
		if _, err := os.Stat(filepath.Join(local, "go.mod")); err != nil {
			return "", nil, fmt.Errorf("%s does not look like the Phoenix template (no go.mod)", local)
		}
		return local, func() {}, nil
	}

	if ref == "" {
		ref = defaultRef()
	}
	fmt.Fprintf(stdout, "Downloading template %s@%s...\n", templateRepo, ref)

	tmp, err := os.MkdirTemp("", "phoenix-template-*")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(tmp) }
	if err := download(ctx, archiveURL(ref), tmp); err != nil {
		cleanup()
		return "", nil, err
	}
	return tmp, cleanup, nil
}

// templatePackages lists the folders directly under the template's pkg/.
func templatePackages(src string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(src, "pkg"))
	if err != nil {
		return nil, fmt.Errorf("the template has no pkg folder: %w", err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// planPackage reads pkg/<name> from the template, renames it for the project and compares
// it with the project's copy.
func planPackage(src, dst, name string, p project) (*pkgPlan, error) {
	plan := &pkgPlan{name: name, files: map[string][]byte{}, modes: map[string]fs.FileMode{}}
	root := filepath.Join(src, "pkg", name)

	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, file)
		if err != nil {
			return err
		}
		if skipped(filepath.ToSlash(rel), d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}

		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		inPkg, _ := filepath.Rel(root, file)
		inPkg = filepath.ToSlash(inPkg)
		plan.files[inPkg] = rename(filepath.ToSlash(rel), content, p)
		plan.modes[inPkg] = info.Mode().Perm()
		return nil
	})
	if err != nil {
		return nil, err
	}

	local := filepath.Join(dst, "pkg", name)
	if _, err := os.Stat(local); errors.Is(err, fs.ErrNotExist) {
		plan.status = pkgNew
		plan.changed = sortedKeys(plan.files)
		return plan, nil
	}

	for _, f := range sortedKeys(plan.files) {
		current, err := os.ReadFile(filepath.Join(local, filepath.FromSlash(f)))
		if err != nil || !sameContent(f, current, plan.files[f]) {
			plan.changed = append(plan.changed, f)
		}
	}
	_ = filepath.WalkDir(local, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".DS_Store" {
			return nil
		}
		rel, _ := filepath.Rel(local, file)
		if rel = filepath.ToSlash(rel); plan.files[rel] == nil {
			plan.localOnly = append(plan.localOnly, rel)
		}
		return nil
	})

	plan.status = pkgUpToDate
	if len(plan.changed) > 0 {
		plan.status = pkgDifferent
	}
	return plan, nil
}

// sameContent ignores gofmt-only differences, e.g. import order in projects created before
// the CLI formatted Go files.
func sameContent(name string, a, b []byte) bool {
	if strings.HasSuffix(name, ".go") {
		a, b = gofmt(a), gofmt(b)
	}
	return bytes.Equal(a, b)
}

// addMissingDependencies adds every template package that a package about to be written
// imports and the project does not have, so the project still builds.
func addMissingDependencies(plans map[string]*pkgPlan, src, dst string, p project) error {
	for {
		added := false
		for _, name := range sortedKeys(plans) {
			plan := plans[name]
			if plan.status == pkgUpToDate {
				continue
			}
			for _, dep := range importedPackages(plan, p.Module) {
				if plans[dep] != nil {
					continue
				}
				if _, err := os.Stat(filepath.Join(dst, "pkg", dep)); err == nil {
					continue
				}
				if _, err := os.Stat(filepath.Join(src, "pkg", dep)); err != nil {
					continue // not a template package; go build will say what is wrong
				}
				depPlan, err := planPackage(src, dst, dep, p)
				if err != nil {
					return err
				}
				depPlan.neededBy = name
				plans[dep] = depPlan
				added = true
			}
		}
		if !added {
			return nil
		}
	}
}

// importedPackages returns the pkg/<name> folders that the plan's Go files import.
func importedPackages(plan *pkgPlan, module string) []string {
	re := regexp.MustCompile(`"` + regexp.QuoteMeta(module) + `/pkg/([^/"]+)`)
	seen := map[string]bool{}
	for f, content := range plan.files {
		if !strings.HasSuffix(f, ".go") {
			continue
		}
		for _, m := range re.FindAllSubmatch(content, -1) {
			if dep := string(m[1]); dep != plan.name {
				seen[dep] = true
			}
		}
	}
	return sortedKeys(seen)
}

func applyPlans(plans map[string]*pkgPlan, opts pkgOptions, stdout io.Writer) error {
	explicit := len(opts.names) > 0
	var wrote, skipped bool

	for _, name := range sortedKeys(plans) {
		plan := plans[name]
		label := "pkg/" + name

		switch {
		case plan.status == pkgUpToDate:
			if explicit {
				fmt.Fprintf(stdout, "  %-18s up to date\n", label)
			}
			continue
		case plan.status == pkgDifferent && !opts.force:
			fmt.Fprintf(stdout, "  %-18s differs from the template: %s (\"phoenix pkg %s --force\" overwrites it)\n",
				label, strings.Join(plan.changed, ", "), name)
			skipped = true
			continue
		}

		verb := "added"
		if plan.status == pkgDifferent {
			verb = "updated"
		}
		if opts.dryRun {
			verb = "would be " + verb
		}
		note := ""
		if plan.neededBy != "" {
			note = fmt.Sprintf(" (needed by pkg/%s)", plan.neededBy)
		}
		fmt.Fprintf(stdout, "  %-18s %s: %s%s\n", label, verb, strings.Join(plan.changed, ", "), note)
		if len(plan.localOnly) > 0 {
			fmt.Fprintf(stdout, "  %-18s kept files the template does not have: %s\n", "", strings.Join(plan.localOnly, ", "))
		}

		if !opts.dryRun {
			if err := writePackage(plan, opts.dir); err != nil {
				return err
			}
		}
		wrote = true
	}

	switch {
	case !wrote && !skipped:
		fmt.Fprintln(stdout, "Every package is up to date.")
	case wrote && !opts.dryRun:
		fmt.Fprintln(stdout, "\nNext: go mod tidy && go build ./... && go test ./pkg/...")
		fmt.Fprintln(stdout, "A new package may need wiring (config, bootstrap); see the template's readme.")
	case wrote:
		fmt.Fprintln(stdout, "\nDry run: nothing was written.")
	}
	return nil
}

// writePackage writes the template's files. Files only the project has are left alone.
func writePackage(plan *pkgPlan, dst string) error {
	for _, f := range plan.changed {
		target := filepath.Join(dst, "pkg", plan.name, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, plan.files[f], plan.modes[f]); err != nil {
			return err
		}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
