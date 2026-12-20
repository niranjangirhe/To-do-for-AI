// Command todo is To-do for AI: the background server, the MCP stdio
// bridge, and the CLI, in one binary. Only `version` exists so far;
// `serve` and `mcp` come next (docs/MCP-SERVER-PLAN.md §3).
package main

import (
	"fmt"
	"os"

	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Printf("todo %s (schema v%d)\n", version, store.LatestVersion())
		return
	}
	fmt.Fprintln(os.Stderr, "usage: todo version\n\n(serve, mcp and the CLI commands are not built yet)")
	os.Exit(2)
}
