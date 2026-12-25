package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeConfig writes a file and returns its path.
func writeConfig(t *testing.T, directory, name, content string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadConfigCollectsNames(t *testing.T) {
	directory := t.TempDir()
	path := writeConfig(t, directory, "config", strings.Join([]string{
		"# Host commented-out",
		"Include parts/*.conf ${MUTASCOPE_TEST_PARTS}/more ${MUTASCOPE_TEST_MISSING}",
		"Host web www",
		"  HostName web.example.com",
		"HOST = equals",
		"host\t\"quoted name\" 'single' es\\\"caped back\\\\slash  # not a host",
		"Host *.example.com !secret.example.com plain",
		"Host -oProxyCommand=evil",
		"Match host other",
		"Host last",
	}, "\r\n"))
	writeConfig(t, directory, "parts/b.conf", "Host second\n")
	writeConfig(t, directory, "parts/a.conf", "Host first\n")
	writeConfig(t, directory, "elsewhere/more", "Host variable\n")
	t.Setenv("MUTASCOPE_TEST_PARTS", "elsewhere")
	writeConfig(t, directory, "parts/ignored.txt", "Host ignored\n")

	config, err := readConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"first", "second", "variable", "web", "www", "equals", "quoted name", "single", `es"caped`, `back\slash`, "plain", "last"}
	if !slices.Equal(config.names, want) {
		t.Errorf("names = %q, want %q", config.names, want)
	}
	for _, part := range []string{"Host last", "Host first", "Host second"} {
		if !strings.Contains(config.text, part) {
			t.Errorf("text = %q, want it to have %q", config.text, part)
		}
	}
}

func TestReadConfigWithoutFile(t *testing.T) {
	config, err := readConfig(filepath.Join(t.TempDir(), "config"))
	if err != nil || len(config.names) != 0 {
		t.Errorf("readConfig = %+v, %v, want an empty configuration", config, err)
	}
}

func TestReadConfigStopsIncludeLoop(t *testing.T) {
	directory := t.TempDir()
	path := writeConfig(t, directory, "config", "Host web\nInclude config\n")
	if _, err := readConfig(path); err == nil {
		t.Error("readConfig accepted a file that includes itself")
	}
}
