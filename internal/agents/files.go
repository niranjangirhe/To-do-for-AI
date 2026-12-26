package agents

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// --- JSON configs: Claude Code (~/.claude.json) and Antigravity ---
// Both keep servers under a top-level "mcpServers" object.

type jsonEntry struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func readJSONObject(path string) (map[string]json.RawMessage, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil {
		return nil, err
	}
	obj := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(data)) == 0 {
		return obj, nil
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON (%v); fix or remove it first", path, err)
	}
	return obj, nil
}

func readServers(path string, obj map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	servers := map[string]json.RawMessage{}
	if raw, ok := obj["mcpServers"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &servers); err != nil {
			return nil, fmt.Errorf("%s: mcpServers is not an object (%v)", path, err)
		}
	}
	return servers, nil
}

func readJSONEntry(path string) (*entry, error) {
	obj, err := readJSONObject(path)
	if err != nil {
		return nil, err
	}
	servers, err := readServers(path, obj)
	if err != nil {
		return nil, err
	}
	raw, ok := servers[ServerName]
	if !ok {
		raw, ok = servers[oldName]
	}
	if !ok {
		return nil, nil
	}
	var je jsonEntry
	if err := json.Unmarshal(raw, &je); err != nil {
		return nil, fmt.Errorf("%s: the %s entry is malformed (%v)", path, ServerName, err)
	}
	return &entry{Command: je.Command, Args: je.Args}, nil
}

// writeJSONEntry sets our entry to want, or deletes it when want is nil.
// Claude Code entries also carry "type" and "env", as `claude mcp add` writes.
func writeJSONEntry(path string, want *entry, claude bool) error {
	obj, err := readJSONObject(path)
	if err != nil {
		return err
	}
	servers, err := readServers(path, obj)
	if err != nil {
		return err
	}
	if want == nil {
		delete(servers, ServerName)
	} else {
		var v any = jsonEntry{Command: want.Command, Args: want.Args}
		if claude {
			v = struct {
				Type    string            `json:"type"`
				Command string            `json:"command"`
				Args    []string          `json:"args"`
				Env     map[string]string `json:"env"`
			}{"stdio", want.Command, want.Args, map[string]string{}}
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		servers[ServerName] = raw
	}
	return writeServers(path, obj, servers)
}

func writeServers(path string, obj, servers map[string]json.RawMessage) error {
	rawServers, err := json.Marshal(servers)
	if err != nil {
		return err
	}
	obj["mcpServers"] = rawServers

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(obj); err != nil {
		return err
	}
	return writeFileAtomic(path, buf.Bytes())
}

// --- Codex: ~/.codex/config.toml ---
// Edited as text so the user's comments, order and other tables stay as
// they are. Only our [mcp_servers.fetchup] table (and its sub-tables)
// is replaced. The result is parsed again before it is written.

type codexFile struct {
	MCPServers map[string]struct {
		Command string   `toml:"command"`
		Args    []string `toml:"args"`
	} `toml:"mcp_servers"`
}

func parseCodex(text string) (*entry, error) {
	var f codexFile
	if _, err := toml.Decode(text, &f); err != nil {
		return nil, err
	}
	s, ok := f.MCPServers[ServerName]
	if !ok {
		s, ok = f.MCPServers[oldName]
	}
	if !ok {
		return nil, nil
	}
	return &entry{Command: s.Command, Args: s.Args}, nil
}

func readCodexEntry(path string) (*entry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e, err := parseCodex(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s has a TOML error (%v); fix it first", path, err)
	}
	return e, nil
}

// isOurTable reports whether a TOML table header line names our table or
// one of its sub-tables, e.g. [mcp_servers.fetchup] or
// [mcp_servers."fetchup".env].
func isOurTable(line, server string) (header, ours bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "[") {
		return false, false
	}
	name := strings.Trim(t, "[]")
	if i := strings.Index(name, "]"); i >= 0 { // trailing comment after the header
		name = name[:i]
	}
	name = strings.NewReplacer(`"`, "", `'`, "", " ", "", "\t", "").Replace(name)
	base := "mcp_servers." + server
	return true, name == base || strings.HasPrefix(name, base+".")
}

// dropCodexTable returns text without the tables of server, and without
// blank lines at the end.
func dropCodexTable(text, server string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines)+4)
	in := false
	for _, l := range lines {
		if header, ours := isOurTable(l, server); header {
			in = ours
		}
		if !in {
			out = append(out, l)
		}
	}
	// Drop blank lines left at the end, then end with exactly one newline.
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

// editCodex returns text with our table set to want, or removed when want
// is nil.
func editCodex(text string, want *entry) string {
	s := dropCodexTable(text, ServerName)
	if want != nil {
		quoted := make([]string, len(want.Args))
		for i, a := range want.Args {
			quoted[i] = tomlQuote(a)
		}
		block := fmt.Sprintf("[mcp_servers.%s]\ncommand = %s\nargs = [%s]", ServerName, tomlQuote(want.Command), strings.Join(quoted, ", "))
		if s != "" {
			s += "\n\n"
		}
		s += block
	}
	if s != "" {
		s += "\n"
	}
	return s
}

func writeCodexEntry(path string, want *entry) error {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text := string(data)
	if _, err := parseCodex(text); err != nil {
		return fmt.Errorf("%s has a TOML error (%v); fix it first", path, err)
	}
	next := editCodex(text, want)
	got, err := parseCodex(next)
	if err != nil {
		return fmt.Errorf("editing %s would break it (%v); add the %s entry by hand", path, err, ServerName)
	}
	if !sameEntry(got, want) {
		return fmt.Errorf("couldn't edit the %s entry in %s (it may be written as dotted keys or an inline table); change it by hand", ServerName, path)
	}
	return writeFileAtomic(path, []byte(next))
}

func sameEntry(a, b *entry) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Command == b.Command && slices.Equal(a.Args, b.Args)
}

// tomlQuote writes s as a TOML basic string.
func tomlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
