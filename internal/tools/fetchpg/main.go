// Command fetchpg puts the Postgres that To-do for AI bundles into
// build/postgres/<platform>: it downloads the pinned package, checks its
// checksum, and keeps only the files a local to-do list needs (about 130 MB
// of 330 MB on a Mac). Run it with `make postgres`.
//
//	go run ./internal/tools/fetchpg [-platform windows-amd64] [-o folder]
//
// The packages are the "embedded-postgres-binaries" by zonky.io on Maven
// Central. To move to a new Postgres, change version and the checksums
// (published next to each package as .sha256). A new major version also
// needs localpg.Major changed and a way to convert existing databases.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	version = "18.7.0"
	baseURL = "https://repo1.maven.org/maven2/io/zonky/test/postgres"
)

// The Mac packages for both processors hold the same universal programs.
var packages = map[string]struct{ name, sha256 string }{
	"darwin-universal": {"darwin-arm64v8", "42b3812af4fd991ba3b06378590069b082a5912c77ee35b54b25800fcfc52af1"},
	"linux-amd64":      {"linux-amd64", "10a1954a80519c634b59a9c452c3a4c5ea24c409fa0a65ba28b76f36157edecc"},
	"linux-arm64":      {"linux-arm64v8", "762b7e43792918748e1e19c027f3ea2b294e8574c58a110faeef0e239affac0f"},
	"windows-amd64":    {"windows-amd64", "789d0261833f6c1fc9ea9e0a882ba5ef5d49366144516a44ed6fd7461d08c3f8"},
}

func main() {
	def := runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "darwin" {
		def = "darwin-universal"
	}
	platform := flag.String("platform", def, "darwin-universal, linux-amd64, linux-arm64 or windows-amd64")
	out := flag.String("o", "", "output folder (default build/postgres/<platform>)")
	flag.Parse()
	if *out == "" {
		*out = filepath.Join("build", "postgres", *platform)
	}
	if err := run(*platform, *out); err != nil {
		fmt.Fprintln(os.Stderr, "fetchpg:", err)
		os.Exit(1)
	}
}

func run(platform, out string) error {
	pkg, ok := packages[platform]
	if !ok {
		return fmt.Errorf("no Postgres package for %s", platform)
	}
	marker := filepath.Join(out, "VERSION")
	want := version + " " + pkg.sha256
	if b, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(b)) == want {
		fmt.Printf("Postgres %s for %s is already in %s\n", version, platform, out)
		return nil
	}

	parent := filepath.Dir(out)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, ".fetch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	jar := filepath.Join(work, "package.jar")
	name := "embedded-postgres-binaries-" + pkg.name
	if err := download(fmt.Sprintf("%s/%s/%s/%s-%s.jar", baseURL, name, version, name, version), jar, pkg.sha256); err != nil {
		return err
	}
	full := filepath.Join(work, "full")
	if err := unpack(jar, work, full); err != nil {
		return err
	}
	slim := filepath.Join(work, "slim")
	if err := trim(full, slim); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(slim, "VERSION"), []byte(want+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	if err := os.Rename(slim, out); err != nil {
		return err
	}
	fmt.Printf("Postgres %s for %s is in %s\n", version, platform, out)
	return nil
}

func download(url, dst, sum string) error {
	fmt.Println("downloading", url)
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), resp.Body)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum {
		return fmt.Errorf("checksum mismatch for %s: got %s, want %s", url, got, sum)
	}
	return nil
}

// unpack extracts the .txz inside the jar (a zip file) into dir.
func unpack(jar, work, dir string) error {
	z, err := zip.OpenReader(jar)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if path.Ext(f.Name) != ".txz" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		defer r.Close()
		txz := filepath.Join(work, "postgres.txz")
		w, err := os.Create(txz)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, r)
		if err := errors.Join(err, w.Close()); err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		tar := "tar"
		if runtime.GOOS == "windows" {
			// Windows's own tar reads .xz; the one from Git may not.
			tar = filepath.Join(os.Getenv("SystemRoot"), "System32", "tar.exe")
		}
		if b, err := exec.Command(tar, "-xJf", txz, "-C", dir).CombinedOutput(); err != nil {
			return fmt.Errorf("unpack: %w: %s", err, b)
		}
		return nil
	}
	return errors.New("no .txz in the package")
}

// Programs we run, and the two modules initdb installs: the PL/pgSQL
// language (our append-only trigger) and word stemming (search).
var (
	programs = []string{"postgres", "initdb", "pg_ctl"}
	modules  = []string{"plpgsql", "dict_snowball"}
)

// trim copies what we need from the package in src to dst, at the same
// paths: Postgres finds its files relative to its programs.
func trim(src, dst string) error {
	byName := map[string][]string{} // file name -> paths relative to src
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(src, p)
		byName[d.Name()] = append(byName[d.Name()], rel)
		return err
	})
	if err != nil {
		return err
	}

	keep := map[string]bool{}
	var queue []string
	add := func(rel string) {
		if !keep[rel] {
			keep[rel] = true
			queue = append(queue, rel)
		}
	}
	find := func(what string, exts ...string) error {
		for _, ext := range exts {
			if ps := byName[what+ext]; len(ps) > 0 {
				add(ps[0])
				return nil
			}
		}
		return fmt.Errorf("%s is not in the package", what)
	}
	for _, p := range programs {
		if err := find(p, "", ".exe"); err != nil {
			return err
		}
	}
	for _, m := range modules {
		if err := find(m, ".dylib", ".so", ".dll"); err != nil {
			return err
		}
	}
	for len(queue) > 0 {
		rel := queue[0]
		queue = queue[1:]
		libs, err := imports(filepath.Join(src, rel))
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		for _, l := range libs {
			// Anything not in the package is part of the system.
			if ps := byName[path.Base(l)]; len(ps) > 0 {
				add(ps[0])
			}
		}
	}

	// share/ holds what initdb needs; extensions we don't use are left out.
	share, err := findShare(src)
	if err != nil {
		return err
	}
	err = filepath.WalkDir(filepath.Join(src, share), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if filepath.Base(filepath.Dir(p)) != "extension" || strings.HasPrefix(d.Name(), "plpgsql") {
			keep[rel] = true
		}
		return err
	})
	if err != nil {
		return err
	}
	return copyFiles(src, dst, keep)
}

func findShare(src string) (string, error) {
	for _, d := range []string{filepath.Join("share", "postgresql"), "share"} {
		if _, err := os.Stat(filepath.Join(src, d, "postgres.bki")); err == nil {
			return d, nil
		}
	}
	return "", errors.New("share/postgres.bki is not in the package")
}

// copyFiles copies the files, turning copies of the same library under
// several names into links (Windows packages have none).
func copyFiles(src, dst string, keep map[string]bool) error {
	var rels []string
	for rel := range keep {
		rels = append(rels, rel)
	}
	// Longest name first, so libfoo.1.dylib links to libfoo.1.2.dylib.
	sort.Slice(rels, func(i, j int) bool {
		if len(rels[i]) != len(rels[j]) {
			return len(rels[i]) > len(rels[j])
		}
		return rels[i] < rels[j]
	})
	first := map[string]string{} // folder + content -> file name
	for _, rel := range rels {
		b, err := os.ReadFile(filepath.Join(src, rel))
		if err != nil {
			return err
		}
		st, err := os.Stat(filepath.Join(src, rel))
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if n := filepath.Base(rel); strings.Contains(n, ".dylib") || strings.Contains(n, ".so") {
			sum := sha256.Sum256(b)
			key := filepath.Dir(rel) + hex.EncodeToString(sum[:])
			if target, ok := first[key]; ok {
				if err := os.Symlink(target, to); err != nil {
					return err
				}
				continue
			}
			first[key] = n
		}
		if err := os.WriteFile(to, b, st.Mode().Perm()|0o600); err != nil {
			return err
		}
	}
	return nil
}

// imports lists the libraries a program or library needs.
func imports(file string) ([]string, error) {
	if f, err := macho.OpenFat(file); err == nil {
		defer f.Close()
		var all []string
		for _, a := range f.Arches {
			libs, err := a.ImportedLibraries()
			if err != nil {
				return nil, err
			}
			all = append(all, libs...)
		}
		return all, nil
	}
	if f, err := macho.Open(file); err == nil {
		defer f.Close()
		return f.ImportedLibraries()
	}
	if f, err := elf.Open(file); err == nil {
		defer f.Close()
		return f.ImportedLibraries()
	}
	f, err := pe.Open(file)
	if err != nil {
		return nil, errors.New("not a program or library")
	}
	defer f.Close()
	// ImportedLibraries returns nothing for PE files; symbols are "name:dll".
	syms, err := f.ImportedSymbols()
	if err != nil {
		return nil, err
	}
	var dlls []string
	for _, s := range syms {
		if i := strings.LastIndexByte(s, ':'); i >= 0 {
			dlls = append(dlls, s[i+1:])
		}
	}
	return dlls, nil
}
