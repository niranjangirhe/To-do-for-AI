package agents

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Rename gives an entry and a guide that an older version added to agent id
// their present name. What else the entry holds, such as tools the user
// allowed, stays. It adds nothing to an agent that isn't set up.
//
// The agent sees the new name after a restart; until then it goes on with the
// bridge it has open.
func (e Env) Rename(id string) (changed bool, err error) {
	e = e.withDefaults()
	switch id {
	case ClaudeCode:
		changed, err = e.renameClaude()
	case Codex:
		changed, err = renameCodexEntry(e.codexConfig())
	case Antigravity, AntigravityIDE:
		// The two share a file.
		changed, err = renameJSONEntry(e.antigravityConfig())
		if err == nil {
			var own bool
			own, err = renameJSONEntry(e.antigravityIDEConfig())
			changed = changed || own
		}
	default:
		return false, fmt.Errorf("%q: %w", id, ErrUnknown)
	}
	if err != nil {
		return changed, err
	}
	skill, err := e.renameSkill(id)
	return changed || skill, err
}

func renameJSONEntry(path string) (bool, error) {
	obj, err := readJSONObject(path)
	if err != nil {
		return false, err
	}
	servers, err := readServers(path, obj)
	if err != nil {
		return false, err
	}
	raw, ok := servers[oldName]
	if !ok {
		return false, nil
	}
	if _, ok := servers[ServerName]; !ok {
		servers[ServerName] = raw
	}
	delete(servers, oldName)
	return true, writeServers(path, obj, servers)
}

// renameClaude uses Claude Code's own command where it can; see claudeCLIAdd.
// The new entry comes first: if that fails, the old one is still there.
func (e Env) renameClaude() (bool, error) {
	path := e.claudeConfig()
	claude, err := e.LookPath("claude")
	if err != nil {
		return renameJSONEntry(path)
	}
	obj, err := readJSONObject(path)
	if err != nil {
		return false, err
	}
	servers, err := readServers(path, obj)
	if err != nil {
		return false, err
	}
	raw, ok := servers[oldName]
	if !ok {
		return false, nil
	}
	if _, ok := servers[ServerName]; !ok {
		if out, err := e.Run(claude, "mcp", "add-json", "--scope", "user", ServerName, string(raw)); err != nil {
			return false, fmt.Errorf("claude mcp add-json: %v: %s", err, strings.TrimSpace(string(out)))
		}
	}
	if out, err := e.Run(claude, "mcp", "remove", "--scope", "user", oldName); err != nil {
		return true, fmt.Errorf("claude mcp remove: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return true, nil
}

// oldCodexHeader matches the start of a header of our old table or one of its
// sub-tables, up to the character after the name.
var oldCodexHeader = regexp.MustCompile(`(?m)^([ \t]*\[[ \t]*mcp_servers[ \t]*\.[ \t]*)(?:` + oldName + `|"` + oldName + `"|'` + oldName + `')([ \t]*[.\]])`)

func renameCodexEntry(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	text := string(data)
	before, err := parseCodex(text)
	if err != nil {
		return false, fmt.Errorf("%s has a TOML error (%v); fix it first", path, err)
	}
	if !oldCodexHeader.MatchString(text) {
		return false, nil
	}
	next := oldCodexHeader.ReplaceAllString(text, "${1}"+ServerName+"${2}")
	if dropCodexTable(text, ServerName) != strings.TrimRight(text, " \t\r\n") {
		next = dropCodexTable(text, oldName) + "\n" // there is a new one already
	}
	if after, err := parseCodex(next); err != nil || !sameEntry(before, after) {
		return false, fmt.Errorf("couldn't rename the %s entry in %s to %s; change it by hand", oldName, path, ServerName)
	}
	return true, writeFileAtomic(path, []byte(next))
}

// renameSkill puts this version's guide in the place of one we installed
// under the old name. One the user changed stays as it is.
func (e Env) renameSkill(id string) (bool, error) {
	dir := filepath.Join(filepath.Dir(e.skillDir(id)), oldName)
	st, err := readSkillState(dir, oldSkillMark)
	if err != nil || (st != skillCurrent && st != skillOutdated) {
		return false, err
	}
	if _, err := e.installSkill(id); err != nil {
		return false, err
	}
	return true, deleteSkill(dir, oldSkillMark)
}
