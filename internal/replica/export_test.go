package replica

import (
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/store"
)

func init() { retryMin, retryMax = 20*time.Millisecond, 200*time.Millisecond }

// Local is the copy's own database.
func (c *Copy) Local() *store.DB { return c.local }

func SetStall(d time.Duration) (before time.Duration)     { before, stall = stall, d; return }
func SetLookAgain(d time.Duration) (before time.Duration) { before, lookAgain = lookAgain, d; return }
func SetSendFor(d time.Duration) (before time.Duration)   { before, sendFor = sendFor, d; return }
func SetLateAfter(d time.Duration) (before time.Duration) { before, lateAfter = lateAfter, d; return }
