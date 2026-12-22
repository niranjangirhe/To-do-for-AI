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

// dbTime is t as the database keeps it: UTC, whole microseconds.
func dbTime(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }
