package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const root = "../../.."

// These fail when a dependency moves and its license wasn't looked at, long
// before a release build does.
func TestPinnedVersionsMatchTheApps(t *testing.T) {
	for _, c := range []struct{ file, pattern, want string }{
		{"internal/tools/fetchpg/main.go", `version = "([^"]+)"`, postgresVersion},
		{"apps/mac/Package.swift", sparklePin.String(), sparkleVersion},
		{"apps/windows/TodoForAI/TodoForAI.csproj", `Include="Velopack" Version="([^"]+)"`, velopackVersion},
	} {
		b, err := os.ReadFile(filepath.Join(root, c.file))
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(c.pattern).FindSubmatch(b)
		if m == nil || string(m[1]) != c.want {
			t.Errorf("%s no longer has version %s: check the new version's license, then update main.go", c.file, c.want)
		}
	}
}

func TestLibraries(t *testing.T) {
	cs, err := librariesFor([]string{"postgres.exe", "LIBPQ.dll", "libiconv-2.dll", "vcruntime140_1.dll"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range cs {
		names = append(names, c.name)
		if c.text == "" && c.note == "" {
			t.Errorf("%s has no license text", c.name)
		}
	}
	if got := strings.Join(names, ", "); got != "PostgreSQL, GNU libiconv, Microsoft Visual C++ runtime" {
		t.Errorf("got %s", got)
	}
	if _, err := librariesFor([]string{"libnew.dll"}); err == nil {
		t.Error("an unknown library passed")
	}
	for _, l := range libraries {
		if l.license != "" {
			if text, err := pinned(l.license); err != nil || text == "" {
				t.Errorf("%s: no license text: %v", l.name, err)
			}
		}
	}
}

func TestLicenseFiles(t *testing.T) {
	dir := t.TempDir()
	if _, err := licenseFiles(dir); err == nil {
		t.Error("a package without a license passed")
	}
	for name, text := range map[string]string{
		"LICENSE": "\ufeffmain\r\n", "THIRD-PARTY-NOTICES.TXT": "others", "license.go": "package x", "README.md": "readme",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := licenseFiles(dir)
	if err != nil || !strings.HasPrefix(got, "main\n") || !strings.Contains(got, "others") || strings.Contains(got, "readme") || strings.Contains(got, "package x") {
		t.Errorf("got %q, %v", got, err)
	}
}
