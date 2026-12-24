// Command notices writes THIRD-PARTY-NOTICES.txt for one of the apps: the
// license of every piece of other people's software inside it. The build
// scripts run it, so the file always matches what is being shipped.
//
//	go run ./internal/tools/notices -platform darwin -o file
//	go run ./internal/tools/notices -platform windows -app dist/windows/app -o file
//
// Go modules, web packages and .NET bring their license files along, and
// those are read from the installed packages. The rest (Postgres and its
// libraries, Sparkle, Velopack) don't, so their texts are in licenses/,
// copied from the source of the version named in this file. The command
// fails when it finds something it has no license for, or when one of those
// versions changed: check the new version's license, update licenses/ if
// the text is different, then the version here.
package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

//go:embed licenses/*.txt
var licenses embed.FS

const (
	postgresVersion = "18.7.0" // fetchpg's version; libraries below belong to it
	sparkleVersion  = "2.11.0"
	velopackVersion = "1.2.161"
)

// component is one piece of software and its license.
type component struct {
	name, version, url string
	note               string // what the license asks us to say, or how it reached the app
	text               string
}

// library is software inside the Postgres package. Its files are recognized
// by the start of their names.
type library struct {
	component
	license string // file in licenses/
	files   []string
}

const lgplNote = `This library is free software under the GNU Lesser General Public License,
version 2.1 or later. It is an unmodified, separate file in the app's
postgres folder, and you may replace it with your own build of it.
Source code: `

var libraries = []library{
	{component{name: "PostgreSQL", version: "18.7", url: "https://www.postgresql.org"}, "postgresql",
		[]string{"postgres", "initdb", "pg_ctl", "libpq.", "plpgsql."}},
	{component{name: "Snowball (word stemming in PostgreSQL)", url: "https://snowballstem.org"}, "snowball",
		[]string{"dict_snowball."}},
	{component{name: "OpenSSL", version: "3.5.9", url: "https://www.openssl.org"}, "openssl",
		[]string{"libcrypto", "libssl"}},
	{component{name: "ICU", version: "77.1", url: "https://icu.unicode.org"}, "icu",
		[]string{"icudt", "icuin", "icuuc", "libicudata", "libicui18n", "libicuuc"}},
	{component{name: "libxml2", version: "2.15.4", url: "https://gitlab.gnome.org/GNOME/libxml2"}, "libxml2",
		[]string{"libxml2."}},
	{component{name: "LZ4", version: "1.11.1", url: "https://github.com/lz4/lz4"}, "lz4",
		[]string{"liblz4."}},
	{component{name: "Zstandard", version: "1.5.7", url: "https://github.com/facebook/zstd"}, "zstd",
		[]string{"libzstd."}},
	{component{name: "zlib", version: "1.4", url: "https://zlib.net"}, "zlib",
		[]string{"zlib1.", "libz."}},
	{component{name: "GNU libiconv", version: "1.19", url: "https://www.gnu.org/software/libiconv/",
		note: lgplNote + "https://ftp.gnu.org/gnu/libiconv/libiconv-1.19.tar.gz"}, "lgpl-2.1",
		[]string{"libiconv"}},
	{component{name: "GNU gettext (libintl)", version: "0.19.8", url: "https://www.gnu.org/software/gettext/",
		note: lgplNote + "https://ftp.gnu.org/gnu/gettext/gettext-0.19.8.tar.xz"}, "lgpl-2.1",
		[]string{"libintl"}},
	{component{name: "MIT Kerberos (with libcom_err)", version: "1.22.3", url: "https://web.mit.edu/kerberos/"}, "krb5",
		[]string{"libkrb5", "libk5crypto", "libgssapi_krb5", "libcom_err"}},
	{component{name: "Microsoft Visual C++ runtime", url: "https://visualstudio.microsoft.com/license-terms/",
		note: "Copyright (c) Microsoft Corporation. All rights reserved. Distributed under\nthe Microsoft Visual Studio license terms for redistributable files."}, "",
		[]string{"vcruntime140", "msvcp140", "concrt140"}},
}

const windowsSDKNote = `Copyright (c) Microsoft Corporation. All rights reserved. Distributed under
the Windows SDK license terms: https://aka.ms/WinSDKLicenseURL
C#/WinRT (WinRT.Runtime.dll) is under the license below.`

func main() {
	platform := flag.String("platform", "", "darwin or windows")
	app := flag.String("app", "", "Windows: the published app folder")
	out := flag.String("o", "THIRD-PARTY-NOTICES.txt", "output file")
	flag.Parse()
	n, err := run(*platform, *app, *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
	fmt.Printf("%d third-party notices are in %s\n", n, *out)
}

func run(platform, app, out string) (int, error) {
	var all []component
	add := func(cs []component, err error) error {
		all = append(all, cs...)
		return err
	}
	var err error
	switch platform {
	case "darwin":
		err = errors.Join(
			add(postgres(filepath.Join("build", "postgres", "darwin-universal"))),
			add(sparkle(filepath.Join("apps", "mac", "Package.swift"))),
			add(goModules("darwin", "arm64", "amd64")))
	case "windows":
		if app == "" {
			return 0, errors.New("-platform windows needs -app")
		}
		err = errors.Join(
			add(postgres(filepath.Join("build", "postgres", "windows-amd64"))),
			add(dotnet(filepath.Join(app, "TodoForAI.deps.json"))),
			add(goModules("windows", "amd64")))
	default:
		return 0, errors.New("-platform must be darwin or windows")
	}
	if err = errors.Join(err, add(webPackages(filepath.Join("apps", "viewer")))); err != nil {
		return 0, err
	}
	return len(all), os.WriteFile(out, render(all), 0o644)
}

func render(all []component) []byte {
	var b strings.Builder
	b.WriteString("To-do for AI includes the software listed here, made by other people and\n" +
		"shared under the licenses that follow. To-do for AI's own license is in the\n" +
		"LICENSE.txt file next to this one.\n\n")
	for _, c := range all {
		fmt.Fprintf(&b, "  %s\n", c.title())
	}
	for _, c := range all {
		fmt.Fprintf(&b, "\n%s\n%s\n%s\n%[1]s\n\n", strings.Repeat("=", 78), c.title(), c.url)
		if c.note != "" {
			b.WriteString(c.note + "\n\n")
		}
		b.WriteString(clean(c.text))
	}
	return []byte(b.String())
}

func (c component) title() string { return strings.TrimSpace(c.name + " " + c.version) }

// clean removes what Notepad and TextEdit show badly: byte order marks,
// form feeds and Windows line ends.
func clean(s string) string {
	s = strings.NewReplacer("\ufeff", "", "\r\n", "\n", "\f", "").Replace(s)
	if s = strings.Trim(s, "\n"); s == "" {
		return ""
	}
	return s + "\n"
}

func pinned(name string) (string, error) {
	b, err := licenses.ReadFile("licenses/" + name + ".txt")
	return string(b), err
}

// postgres lists what is in a folder made by fetchpg.
func postgres(dir string) ([]component, error) {
	b, err := os.ReadFile(filepath.Join(dir, "VERSION"))
	if err != nil {
		return nil, fmt.Errorf("run fetchpg first: %w", err)
	}
	if v, _, _ := strings.Cut(string(b), " "); v != postgresVersion {
		return nil, fmt.Errorf("Postgres is now %s, not %s: check the versions and licenses of it and its libraries", v, postgresVersion)
	}
	var files []string
	for _, sub := range []string{"bin", "lib", filepath.Join("lib", "postgresql")} {
		entries, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() {
				files = append(files, e.Name())
			}
		}
	}
	return librariesFor(files)
}

func librariesFor(files []string) ([]component, error) {
	used := map[int]bool{}
	for _, f := range files {
		i := libraryOf(f)
		if i < 0 {
			return nil, fmt.Errorf("%s in the Postgres package has no license here", f)
		}
		used[i] = true
	}
	var cs []component
	for i, l := range libraries {
		if !used[i] {
			continue
		}
		c := l.component
		if l.license != "" {
			var err error
			if c.text, err = pinned(l.license); err != nil {
				return nil, err
			}
		}
		cs = append(cs, c)
	}
	return cs, nil
}

func libraryOf(file string) int {
	for i, l := range libraries {
		for _, p := range l.files {
			if strings.HasPrefix(strings.ToLower(file), p) {
				return i
			}
		}
	}
	return -1
}

var sparklePin = regexp.MustCompile(`sparkle-project/Sparkle", exact: "([^"]+)"`)

func sparkle(manifest string) ([]component, error) {
	b, err := os.ReadFile(manifest)
	if err != nil {
		return nil, err
	}
	m := sparklePin.FindSubmatch(b)
	if m == nil || string(m[1]) != sparkleVersion {
		return nil, fmt.Errorf("%s doesn't ask for Sparkle %s: check the new version's license", manifest, sparkleVersion)
	}
	text, err := pinned("sparkle")
	return []component{{name: "Sparkle", version: sparkleVersion, url: "https://sparkle-project.org", text: text}}, err
}

// dotnet lists the NuGet packages in the published app, .NET itself among
// them, from the list the publish writes.
func dotnet(depsFile string) ([]component, error) {
	b, err := os.ReadFile(depsFile)
	if err != nil {
		return nil, err
	}
	var deps struct {
		Libraries map[string]struct{ Type string }
	}
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte("\ufeff")), &deps); err != nil {
		return nil, fmt.Errorf("%s: %w", depsFile, err)
	}
	cache := os.Getenv("NUGET_PACKAGES")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		cache = filepath.Join(home, ".nuget", "packages")
	}
	var cs []component
	for _, id := range sortedKeys(deps.Libraries) {
		name, version, _ := strings.Cut(id, "/")
		switch deps.Libraries[id].Type {
		case "project":
		case "runtimepack":
			name = strings.TrimPrefix(name, "runtimepack.")
			if name == "Microsoft.Windows.SDK.NET.Ref" {
				// This package links to its license instead of including it.
				text, err := pinned("cswinrt")
				if err != nil {
					return nil, err
				}
				cs = append(cs, component{name: "Windows SDK for .NET (with C#/WinRT)", version: version, url: "https://aka.ms/WinSDKProjectURL",
					note: windowsSDKNote, text: text})
				continue
			}
			text, err := licenseFiles(filepath.Join(cache, strings.ToLower(name), version))
			if err != nil {
				return nil, err
			}
			cs = append(cs, component{name: name, version: version, url: "https://dotnet.microsoft.com", text: text})
		default:
			if name != "Velopack" || version != velopackVersion {
				return nil, fmt.Errorf("the Windows app contains %s, which has no license here", id)
			}
			text, err := pinned("velopack")
			if err != nil {
				return nil, err
			}
			cs = append(cs, component{name: name, version: version, url: "https://velopack.io", text: text})
		}
	}
	if len(cs) < 2 {
		return nil, fmt.Errorf("%s doesn't list .NET and Velopack", depsFile)
	}
	return cs, nil
}

// goModules lists Go itself and the modules compiled into todo.
func goModules(goos string, arches ...string) ([]component, error) {
	b, err := os.ReadFile(filepath.Join(runtime.GOROOT(), "LICENSE"))
	if errors.Is(err, fs.ErrNotExist) {
		// Homebrew keeps it above GOROOT, which is its libexec folder.
		b, err = os.ReadFile(filepath.Join(runtime.GOROOT(), "..", "LICENSE"))
	}
	if err != nil {
		return nil, err
	}
	cs := []component{{name: "Go", version: strings.TrimPrefix(runtime.Version(), "go"), url: "https://go.dev", text: string(b)}}
	dirs := map[string]string{} // "path version" -> folder
	for _, arch := range arches {
		cmd := exec.Command("go", "list", "-deps", "-f",
			"{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}{{end}}{{end}}", "./cmd/todo")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+arch)
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			if module, dir, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
				dirs[module] = dir
			}
		}
	}
	for _, module := range sortedKeys(dirs) {
		text, err := licenseFiles(dirs[module])
		if err != nil {
			return nil, err
		}
		name, version, _ := strings.Cut(module, " ")
		cs = append(cs, component{name: name, version: version, url: "https://pkg.go.dev/" + name, text: text})
	}
	return cs, nil
}

// webPackages lists the npm packages built into the web page: all that the
// lock file doesn't mark as development tools.
func webPackages(dir string) ([]component, error) {
	b, err := os.ReadFile(filepath.Join(dir, "package-lock.json"))
	if err != nil {
		return nil, err
	}
	var lock struct {
		Packages map[string]struct {
			Version string
			Dev     bool
		}
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return nil, err
	}
	var cs []component
	for _, p := range sortedKeys(lock.Packages) {
		info := lock.Packages[p]
		if p == "" || info.Dev || strings.Contains(p, "node_modules/@types/") { // types leave nothing in the page
			continue
		}
		name := p[strings.LastIndex(p, "node_modules/")+len("node_modules/"):]
		folder := filepath.Join(dir, filepath.FromSlash(p))
		var installed struct{ Version string }
		if b, err := os.ReadFile(filepath.Join(folder, "package.json")); err != nil {
			return nil, fmt.Errorf("run npm ci in %s first: %w", dir, err)
		} else if err := json.Unmarshal(b, &installed); err != nil {
			return nil, err
		}
		if installed.Version != info.Version {
			return nil, fmt.Errorf("%s %s is installed but the lock file has %s: run npm ci in %s", name, installed.Version, info.Version, dir)
		}
		text, err := licenseFiles(folder)
		if err != nil {
			// Some packages name their license without including it.
			var perr error
			if text, perr = pinned(path.Base(name)); perr != nil {
				return nil, err
			}
		}
		cs = append(cs, component{name: name, version: info.Version, url: "https://www.npmjs.com/package/" + name, text: text})
	}
	return cs, nil
}

var licenseName = regexp.MustCompile(`(?i)^(licen[cs]e|copying|copyright|notice|patents|third-?party-?notices)([.-].*)?$`)

// licenseFiles joins the license and notice files at the top of a package.
func licenseFiles(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var texts []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) == ".go" || !licenseName.MatchString(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return "", err
		}
		texts = append(texts, clean(string(b)))
	}
	if len(texts) == 0 {
		return "", fmt.Errorf("%s has no license file", dir)
	}
	return strings.Join(texts, "\n"+strings.Repeat("-", 78)+"\n\n"), nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
