package main

// `todo add` (the first CLI item command; the app's Quick add uses it) and
// `todo cli install` (puts `todo` on the PATH, MAC-APP-PLAN D4).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/niranjangirhe/To-do-for-AI/internal/agents"
	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
)

// endpoint returns the server to talk to and its token, starting it first.
func endpoint(ctx context.Context, home string) (base, token string, err error) {
	cfg, err := config.Load(home)
	if err != nil {
		return "", "", err
	}
	base, token = cfg.Endpoint()
	if err := localserver.Ensure(ctx, localserver.Options{
		BaseURL: base, Token: token, Version: version,
		Start:   func() error { return startServerInBackground(home) },
		Service: appService(),
	}); err != nil {
		return "", "", err
	}
	return base, token, nil
}

// --- todo add ---

const addUsage = `Usage:
  todo add <title> [--summary text] [--notes text] [--priority low|normal|high]
                   [--repo git-remote-url] [--json]
`

func addCmd(ctx context.Context, home string, args []string) error {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, addUsage) }
	summary := fs.String("summary", "", "1–3 sentences: what and why")
	notes := fs.String("notes", "", "notes")
	priority := fs.String("priority", "", "low, normal (default) or high")
	repo := fs.String("repo", "", "git remote URL: files the item under that project")
	asJSON := fs.Bool("json", false, "print the created item as JSON")
	fs.Parse(reorderFlags(args, map[string]bool{"summary": true, "notes": true, "priority": true, "repo": true}))
	title := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if title == "" {
		fs.Usage()
		os.Exit(2)
	}

	base, token, err := endpoint(ctx, home)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{
		"title": title, "summary": *summary, "notes": *notes,
		"priority": *priority, "repo": *repo,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v1/items", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("can't reach the server at %s: %w", base, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusCreated {
		var e struct {
			Error struct {
				Field   string `json:"field"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error.Message != "" {
			return errors.New(strings.TrimSpace(e.Error.Field + " " + e.Error.Message))
		}
		return fmt.Errorf("the server answered %s", resp.Status)
	}
	if *asJSON {
		_, err = os.Stdout.Write(data)
		return err
	}
	var res struct {
		Item struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"item"`
		Similar []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"similar"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return err
	}
	fmt.Printf("Added %s · %s\n", res.Item.ID, res.Item.Title)
	for _, s := range res.Similar {
		fmt.Printf("  similar: %s · %s\n", s.ID, s.Title)
	}
	return nil
}

// --- todo cli ---

const cliUsage = `Usage:
  todo cli install [--user]

Windows: copies todo.exe and todow.exe to
%LOCALAPPDATA%\Programs\fetchup\bin and adds that folder to your PATH
(no admin needed; --user is ignored).

macOS and Linux:

Puts the ` + "`todo`" + ` command on the PATH as a link to this binary:
  (default)  checks /usr/local/bin/todo, which needs an admin to create:
             sudo ln -sfn <this binary> /usr/local/bin/todo
  --user     ~/.local/bin/todo instead, and adds ~/.local/bin to the PATH
             in ~/.zprofile if it isn't there

Either way, a ` + "`make install`" + ` copy at ~/.local/bin/todo is replaced with a
link, so there is one todo per machine, and agents set up for Fetchup
are pointed at the link.
`

func cliCmd(args []string) error {
	if len(args) == 0 || args[0] != "install" {
		return errors.New(cliUsage)
	}
	fs := flag.NewFlagSet("cli install", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, cliUsage) }
	user := fs.Bool("user", false, "link in ~/.local/bin instead of /usr/local/bin")
	fs.Parse(args[1:])

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	self, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	if strings.Contains(self, "go-build") {
		return errors.New("this is a `go run` build in a temp folder; install a built todo instead")
	}
	if windowsSideBySide() {
		return errors.New("FETCHUP_HOME is set; the todo command on the PATH belongs to the default data folder, so it isn't replaced")
	}
	if runtime.GOOS == "windows" {
		// A copy in a fixed folder on the user PATH (no admin, no symlink).
		stable, err := installCLIWindows(self)
		if err != nil {
			return err
		}
		fmt.Printf("✓  todo: %s\n", stable)
		if err := repointAgents(stable); err != nil {
			return err
		}
		// An open agent chat still runs the old copy; next time, then.
		_, _ = removeCLIDir(oldWindowsBinDir())
		return nil
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	userLink := filepath.Join(userHome, ".local", "bin", "todo")
	systemLink := cliLinks()[0]

	if !*user && !pointsTo(systemLink, self) {
		return fmt.Errorf("%s isn't a link to this todo yet; create it with\n  sudo ln -sfn '%s' %s\nor run `todo cli install --user`", systemLink, self, systemLink)
	}
	// ~/.local/bin/todo: created with --user; otherwise only an existing
	// copy is replaced (it usually comes first on the PATH, and a second
	// todo of another version would fight this one over the server, B2).
	if _, err := os.Lstat(userLink); err == nil || *user {
		changed, err := linkTo(userLink, self)
		if err != nil {
			return err
		}
		if changed {
			fmt.Printf("✓  %s → %s\n", userLink, self)
		}
	}
	if *user {
		added, err := addToZprofile(userHome, filepath.Dir(userLink))
		if err != nil {
			return err
		}
		if added {
			fmt.Println("✓  added ~/.local/bin to the PATH in ~/.zprofile (new terminals pick it up)")
		}
	}

	stable, err := stableTodoPath()
	if err != nil {
		return err
	}
	fmt.Printf("✓  todo: %s\n", stable)
	return repointAgents(stable)
}

// pointsTo reports whether link resolves to target.
func pointsTo(link, target string) bool {
	t, err := filepath.EvalSymlinks(link)
	if err != nil {
		return false
	}
	if real, err := filepath.EvalSymlinks(target); err == nil {
		target = real
	}
	return t == target
}

// linkTo makes link a symlink to target. An existing link is replaced; an
// existing file only if it is a todo binary (a `make install` copy).
func linkTo(link, target string) (bool, error) {
	if pointsTo(link, target) {
		if st, err := os.Lstat(link); err == nil && st.Mode()&fs.ModeSymlink != 0 {
			return false, nil
		}
	}
	if st, err := os.Lstat(link); err == nil && st.Mode().IsRegular() && !isTodoBinary(link) {
		return false, fmt.Errorf("%s is some other program; not replacing it", link)
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return false, err
	}
	// Link next to it, then rename over: never a moment without a todo.
	tmp := filepath.Join(filepath.Dir(link), ".todo.link")
	os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, link); err != nil {
		os.Remove(tmp)
		return false, err
	}
	return true, nil
}

func isTodoBinary(path string) bool {
	out, err := exec.Command(path, "version").Output()
	return err == nil && strings.HasPrefix(string(out), "todo ")
}

// addToZprofile appends a PATH line for dir to ~/.zprofile unless the file
// already mentions dir.
func addToZprofile(userHome, dir string) (bool, error) {
	p := filepath.Join(userHome, ".zprofile")
	data, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	rel := "$HOME" + strings.TrimPrefix(dir, userHome)
	if strings.Contains(string(data), dir) || strings.Contains(string(data), rel) || strings.Contains(string(data), "~"+strings.TrimPrefix(dir, userHome)) {
		return false, nil
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return false, err
	}
	defer f.Close()
	prefix := ""
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		prefix = "\n"
	}
	_, err = fmt.Fprintf(f, "%s\n%s\nexport PATH=\"%s:$PATH\"\n", prefix, zprofileMarker, rel)
	return err == nil, err
}

// repointAgents updates agents that are set up for Fetchup to run todo
// (the CLI link), so moving or updating the app doesn't break them. An entry
// with a problem is set up again: that adds what an older version left out.
func repointAgents(todo string) error {
	env, err := agents.Default()
	if err != nil {
		return err
	}
	var failed []string
	for _, st := range env.StatusAll() {
		// No command: the user connected the agent by URL themselves; leave it.
		if !st.Configured || st.Command == "" || (st.Command == todo && st.Problem == "") {
			continue
		}
		if _, err := env.Setup(st.Agent, todo, false); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", st.Name, err))
			continue
		}
		fmt.Printf("✓  %s now runs %s\n", st.Name, todo)
	}
	if len(failed) > 0 {
		return fmt.Errorf("couldn't update %s", strings.Join(failed, "; "))
	}
	return nil
}

// zprofileMarker starts the block addToZprofile writes. It has the app's old
// name, so that uninstalling also finds blocks written before the rename.
const zprofileMarker = "# Added by To-do for AI"

// removeFromZprofile takes out the PATH block addToZprofile wrote, but only
// while dir is empty or gone: once other programs live there, the user
// relies on that PATH line too. Anything else in the file stays as it is.
func removeFromZprofile(userHome, dir string) (bool, error) {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return false, nil
	}
	p := filepath.Join(userHome, ".zprofile")
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	lines := strings.Split(string(data), "\n")
	out := make([]string, 0, len(lines))
	removed := false
	for i := 0; i < len(lines); i++ {
		if lines[i] == zprofileMarker && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "export PATH=") {
			// Also the blank line addToZprofile put before the block.
			if n := len(out); n > 0 && out[n-1] == "" {
				out = out[:n-1]
			}
			i++
			removed = true
			continue
		}
		out = append(out, lines[i])
	}
	if !removed {
		return false, nil
	}
	return true, os.WriteFile(p, []byte(strings.Join(out, "\n")), 0o644)
}
