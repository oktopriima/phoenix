package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseCreateArgs(t *testing.T) {
	tests := []struct {
		args       []string
		name, mod  string
		wantErrSub string
	}{
		{args: []string{"my-api"}, name: "my-api"},
		{args: []string{"my-api", "--module", "x.com/my-api"}, name: "my-api", mod: "x.com/my-api"},
		{args: []string{"--module", "x.com/my-api", "my-api"}, name: "my-api", mod: "x.com/my-api"},
		{args: []string{"--name", "my-api"}, name: "my-api"},
		{args: []string{"--name=my-api", "my-api"}, name: "my-api"},
		{args: []string{}, wantErrSub: "missing project name"},
		{args: []string{"a-api", "b-api"}, wantErrSub: "one project name"},
		{args: []string{"a-api", "--name", "b-api"}, wantErrSub: "given twice"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			opts, err := parseCreateArgs(tt.args, &bytes.Buffer{})
			if tt.wantErrSub != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSub) {
					t.Fatalf("got %v, want error containing %q", err, tt.wantErrSub)
				}
				return
			}
			if err != nil || opts.name != tt.name || opts.module != tt.mod {
				t.Fatalf("got %+v, %v", opts, err)
			}
		})
	}
}

func TestValidateName(t *testing.T) {
	for _, ok := range []string{"api", "driver-api", "a1", "x-2-y"} {
		if err := validateName(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "a", "Driver", "1api", "api-", "my_api", "my api", "../x", strings.Repeat("a", 51)} {
		if err := validateName(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestValidateModule(t *testing.T) {
	for _, ok := range []string{"api", "gitlab.com/parknparcel/driver-api", "example.com/a/b_c.v2"} {
		if err := validateModule(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "a b", "x//y", "/abs", "trailing/"} {
		if err := validateModule(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestRefFor(t *testing.T) {
	for v, want := range map[string]string{
		"devel":                                "master",
		"":                                     "master",
		"v0.2.0":                               "v0.2.0",
		"v0.0.0-20261207041500-abcdef123456":   "abcdef123456",
		"v0.2.1-0.20261207041500-0123456789ab": "0123456789ab",
		"v0.0.0-20261207042424-845b8ddcfa5a+dirty": "master",
		"v1.0.0+incompatible":                      "v1.0.0",
	} {
		if got := refFor(v); got != want {
			t.Errorf("refFor(%q) = %q, want %q", v, got, want)
		}
	}
}

func TestArchiveURL(t *testing.T) {
	if got := archiveURL("v0.2.0"); got != "https://codeload.github.com/oktopriima/phoenix/tar.gz/v0.2.0" {
		t.Fatal(got)
	}
}

func TestUnknownCommand(t *testing.T) {
	if err := run(t.Context(), []string{"destroy"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected an error")
	}
}
