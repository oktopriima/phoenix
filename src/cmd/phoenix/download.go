package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	downloadTimeout = 2 * time.Minute
	// maxArchiveSize guards against a wrong URL streaming something huge.
	maxArchiveSize = 50 << 20
)

// download fetches a GitHub tarball and extracts it into dst, dropping the
// archive's top-level directory (e.g. "phoenix-master/").
func download(ctx context.Context, url, dst string) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download template: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("template not found at %s: check --ref, and that the repository is public", url)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("download template: %s returned %s", url, resp.Status)
	}

	return extractTarGz(io.LimitReader(resp.Body, maxArchiveSize), dst)
}

func extractTarGz(r io.Reader, dst string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("read template archive: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read template archive: %w", err)
		}

		rel, ok, err := stripTopDir(hdr.Name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeFile(target, tr, hdr.FileInfo().Mode().Perm()); err != nil {
				return err
			}
		default:
			// symlinks and other special files are not part of the template
		}
	}
}

// stripTopDir turns "phoenix-master/pkg/x.go" into "pkg/x.go". It reports false
// for the top-level directory itself and for entries such as pax headers, and an
// error for a name that would escape the destination (absolute, or with "..").
func stripTopDir(name string) (string, bool, error) {
	clean := path.Clean(strings.TrimPrefix(name, "./"))
	if !filepath.IsLocal(filepath.FromSlash(clean)) {
		return "", false, fmt.Errorf("template archive has an unsafe path: %q", name)
	}
	_, rest, found := strings.Cut(clean, "/")
	if !found || rest == "" {
		return "", false, nil
	}
	return rest, true, nil
}

func writeFile(target string, r io.Reader, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
