package main

import (
	"fmt"
	"regexp"
	"runtime/debug"
	"strings"
)

const (
	templateRepo       = "github.com/oktopriima/phoenix"
	templateGitHubRepo = "oktopriima/phoenix"
	templateModule     = "github.com/oktopriima/phoenix"
	templateName       = "phoenix"
	defaultBranch      = "master"
)

// version can be set at build time: -ldflags "-X main.version=v1.2.3".
var version = ""

// pseudoVersion matches the versions "go install ...@latest" gives an untagged commit,
// e.g. v0.0.0-20261207041500-abcdef123456, and captures the commit hash.
var pseudoVersion = regexp.MustCompile(`-(?:0\.)?\d{14}-([0-9a-f]{12})$`)

// cliVersion is the version this binary was installed at, e.g. v0.1.0 from "go install ...@v0.1.0".
func cliVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "devel"
}

// defaultRef is the template ref matching this CLI: the same tag for a tagged install,
// the same commit for an untagged one, and the default branch for a local build.
func defaultRef() string {
	return refFor(cliVersion())
}

func refFor(v string) string {
	// A build from a checkout with uncommitted changes ("+dirty") matches no published ref.
	if v == "" || v == "devel" || strings.HasSuffix(v, "+dirty") {
		return defaultBranch
	}
	v, _, _ = strings.Cut(v, "+") // drop other build metadata, e.g. "+incompatible"
	if m := pseudoVersion.FindStringSubmatch(v); m != nil {
		return m[1]
	}
	return v
}

// archiveURL is GitHub's tarball of the template at ref (a branch, tag or commit).
func archiveURL(ref string) string {
	return fmt.Sprintf("https://codeload.github.com/%s/tar.gz/%s", templateGitHubRepo, ref)
}
