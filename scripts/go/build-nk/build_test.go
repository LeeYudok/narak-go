package main

import (
	"debug/pe"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildWindowsWithVersionResource(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll(filepath.Join("cmd", "nk"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"go.mod":                              "module nkfixture\n\ngo 1.22\n",
		filepath.Join("cmd", "nk", "main.go"): "package main\nfunc main() {}\n",
	} {
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config{
		output: filepath.Join(dir, "nk.exe"), goos: "windows", goarch: "amd64",
		product: defaultProduct, description: defaultDescription, version: defaultVersion, trimpath: true,
	}
	if err := run(cfg); err != nil {
		t.Fatal(err)
	}
	binary, err := pe.Open(cfg.output)
	if err != nil {
		t.Fatal(err)
	}
	defer binary.Close()
	if binary.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || binary.Section(".rsrc") == nil {
		t.Fatalf("machine=%#x, resource section=%v", binary.Machine, binary.Section(".rsrc"))
	}
	entries, err := os.ReadDir(filepath.Join("cmd", "nk"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "main.go" {
		t.Fatalf("temporary resource object not removed: %v", entries)
	}
}

func TestBuildRejectsInvalidTargetAndVersion(t *testing.T) {
	for _, tc := range []struct {
		cfg  config
		want string
	}{
		{config{}, "product must not be empty"},
		{config{product: "nk"}, "goos and goarch must not be empty"},
		{config{product: "nk", goos: "windows", goarch: "amd64", version: "invalid"}, "version"},
		{config{product: "nk", goos: "windows", goarch: "386", version: defaultVersion}, "windows/386 resource objects are not supported"},
	} {
		if err := run(tc.cfg); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("run(%+v) = %v, want %q", tc.cfg, err, tc.want)
		}
	}
}
