// Package testutil starts a real To-do for AI server for tests.
package testutil

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/mcpserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/server"
	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// Token is the access token test servers use.
const Token = "test-token-0123456789abcdef"

// Server is a running test server.
type Server struct {
	URL  string
	Svc  *core.Service
	HTTP *httptest.Server
}

// StartServer starts a server on 127.0.0.1 with a fresh database. The test
// package needs a TestMain that calls pgtest.Main.
func StartServer(t *testing.T) *Server {
	t.Helper()
	db, err := store.Open(context.Background(), pgtest.NewDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	svc := core.New(db)
	hs := httptest.NewUnstartedServer(nil)
	h, err := server.Handler(svc, server.Options{
		Token: Token, Version: "test", UserName: "tester",
		BaseURL: "http://" + hs.Listener.Addr().String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	hs.Config.Handler = h
	hs.Start()
	t.Cleanup(func() { hs.Close(); db.Close() })
	return &Server{URL: hs.URL, Svc: svc, HTTP: hs}
}

type headers struct {
	h    http.Header
	base http.RoundTripper
}

func (t headers) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range t.h {
		r.Header[k] = v
	}
	return t.base.RoundTrip(r)
}

// Connect opens an MCP client session to the server over Streamable HTTP,
// as the named client, with the token and optional X-Todo-Agent header.
func Connect(t *testing.T, baseURL, clientName, agentHeader string) *mcp.ClientSession {
	t.Helper()
	h := http.Header{"Authorization": {"Bearer " + Token}}
	if agentHeader != "" {
		h.Set(mcpserver.AgentHeader, agentHeader)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: clientName, Version: "1"}, nil).Connect(context.Background(),
		&mcp.StreamableClientTransport{
			Endpoint:             baseURL + "/mcp",
			HTTPClient:           &http.Client{Transport: headers{h, http.DefaultTransport}},
			DisableStandaloneSSE: true,
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// Call calls a tool and returns its text. It fails the test on protocol
// errors; tool errors come back with isError true.
func Call(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (text string, isError bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

// MustCall is Call that fails the test on a tool error.
func MustCall(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) string {
	t.Helper()
	text, isErr := Call(t, cs, tool, args)
	if isErr {
		t.Fatalf("%s returned an error: %s", tool, text)
	}
	return text
}
