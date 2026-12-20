package core

import (
	"crypto/rand"
	"time"
)

// Lowercase base32 without i, l, o, u, so ids are easy to read aloud and type.
const idAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// newID returns prefix + "_" + n random characters, e.g. "td_8f2k3x".
// Six characters give ~1 billion values; callers retry on the rare collision.
func newID(prefix string, n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	for i := range b {
		b[i] = idAlphabet[int(b[i])%len(idAlphabet)]
	}
	return prefix + "_" + string(b)
}

// Timestamps are stored as fixed-width UTC text so they sort correctly as strings.
const timeLayout = "2006-01-02T15:04:05.000000Z"

func formatTime(t time.Time) string { return t.UTC().Format(timeLayout) }

func parseTime(s string) time.Time {
	t, _ := time.Parse(timeLayout, s)
	return t
}
