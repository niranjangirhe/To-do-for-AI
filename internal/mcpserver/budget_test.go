package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Every agent session loads the tool list and instructions whether it uses
// them or not. Keep them small. Tokens are estimated as characters / 4,
// which is close for English and JSON.
//
// Raised for 0.6: 1700 → 2100 for ask_question and answer_question, and for
// links on create_item and update_item.
const (
	toolsTokenBudget        = 2100
	instructionsTokenBudget = 550
)

func TestTokenBudget(t *testing.T) {
	ctx := context.Background()
	srv := New(nil, "test")
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "t"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	var tools []*mcp.Tool
	for tool, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		tools = append(tools, tool)
	}
	if len(tools) != 11 {
		t.Errorf("tool count = %d, want 11 (adding tools costs every agent session tokens)", len(tools))
	}
	b, _ := json.Marshal(tools)
	toolTokens := len(b) / 4
	instrTokens := len(Instructions) / 4
	t.Logf("tools ≈ %d tokens, instructions ≈ %d tokens", toolTokens, instrTokens)
	if toolTokens > toolsTokenBudget {
		t.Errorf("tool definitions ≈ %d tokens, budget %d", toolTokens, toolsTokenBudget)
	}
	if instrTokens > instructionsTokenBudget {
		t.Errorf("instructions ≈ %d tokens, budget %d", instrTokens, instructionsTokenBudget)
	}
}

// Some agents (Codex) may read only the first 512 characters, so the rules
// from start to finish must be in them.
func TestInstructionsStartWithTheRules(t *testing.T) {
	first := string([]rune(Instructions)[:512])
	for _, want := range []string{"pull_item", "list_items", "ask_question", "context", "parent", "complete_item, what was done and where."} {
		if !strings.Contains(first, want) {
			t.Errorf("%q isn't in the first 512 characters", want)
		}
	}
}
