package bridge

import (
	"io"
	"strings"
	"testing"
)

func TestSkipBOM(t *testing.T) {
	for _, in := range []string{"\ufeff{\"a\":1}\n", "{\"a\":1}\n", "{}", ""} {
		got, err := io.ReadAll(skipBOM(strings.NewReader(in)))
		if err != nil {
			t.Fatal(err)
		}
		if want := strings.TrimPrefix(in, "\ufeff"); string(got) != want {
			t.Errorf("skipBOM(%q) = %q, want %q", in, got, want)
		}
	}
}
