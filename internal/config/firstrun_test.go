package config

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// loadEnv makes the test binary load the config of the folder it names and
// print the token, as one of many `todo` processes would.
const loadEnv = "TODO_FOR_AI_TEST_LOAD"

func TestMain(m *testing.M) {
	if home := os.Getenv(loadEnv); home != "" {
		c, err := Load(home)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Print(c.Token)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// On a first run the app, its server and agents' bridges start at the same
// moment. All must work, with the one token that ends up in the file.
func TestManyProcessesFirstRun(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const rounds, processes = 5, 12
	for round := range rounds {
		home := filepath.Join(t.TempDir(), "todo-for-ai")
		tokens := make([]string, processes)
		errs := make([]error, processes)
		var wg sync.WaitGroup
		for i := range processes {
			wg.Go(func() {
				var out, stderr bytes.Buffer
				cmd := exec.Command(exe)
				// With -race every process otherwise sleeps a second at exit.
				cmd.Env = append(os.Environ(), loadEnv+"="+home, "GORACE=atexit_sleep_ms=0")
				cmd.Stdout, cmd.Stderr = &out, &stderr
				if err := cmd.Run(); err != nil {
					errs[i] = fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
				}
				tokens[i] = out.String()
			})
		}
		wg.Wait()
		saved, err := Load(home)
		if err != nil {
			t.Fatal(err)
		}
		for i := range processes {
			if errs[i] != nil {
				t.Errorf("round %d, process %d: %v", round, i, errs[i])
			} else if tokens[i] != saved.Token {
				t.Errorf("round %d, process %d uses a token that isn't the saved one", round, i)
			}
		}
	}
}
