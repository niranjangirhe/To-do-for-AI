package testutil

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Proxy passes everything on to Postgres, half a round trip later each way.
// It can also fail like a network does.
type Proxy struct {
	Address              string
	Trip                 atomic.Int64 // a time.Duration
	Queries, Connections atomic.Int64
	Received             atomic.Int64 // bytes from Postgres

	// Break the connection at the next commit: BeforeCommit before Postgres
	// gets it, AfterCommit before the client hears that it worked. Each is
	// how many more times to do so.
	BeforeCommit, AfterCommit atomic.Int32

	silent atomic.Bool
	mu     sync.Mutex
	off    bool
	open   map[net.Conn]bool
}

// StartProxy listens on a port of its own until the test ends.
func StartProxy(t *testing.T, to string) *Proxy {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &Proxy{Address: l.Addr().String(), open: map[net.Conn]bool{}}
	t.Cleanup(func() { l.Close(); p.SetOff(true) })
	go func() {
		for {
			client, err := l.Accept()
			if err != nil {
				return
			}
			p.mu.Lock()
			off := p.off
			if !off {
				p.open[client] = true
			}
			p.mu.Unlock()
			if off {
				client.Close()
				continue
			}
			go p.serve(client, to)
		}
	}()
	return p
}

// SetOff breaks all connections and refuses new ones, or takes them again.
func (p *Proxy) SetOff(off bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.off = off
	p.cut()
}

// Cut breaks all connections once.
func (p *Proxy) Cut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cut()
}

func (p *Proxy) cut() {
	for c := range p.open {
		c.Close()
	}
}

// SetSilent keeps connections open but passes nothing on: what is sent then
// is lost, as when a computer was asleep for long. New ones work afterwards.
func (p *Proxy) SetSilent(silent bool) {
	p.silent.Store(silent)
	if !silent {
		p.Cut()
	}
}

func (p *Proxy) serve(client net.Conn, to string) {
	defer func() {
		client.Close()
		p.mu.Lock()
		delete(p.open, client)
		p.mu.Unlock()
	}()
	time.Sleep(time.Duration(p.Trip.Load())) // the TCP handshake
	db, err := net.Dial("tcp", to)
	if err != nil {
		return
	}
	defer db.Close()
	p.Connections.Add(1)
	back := make(chan struct{})
	go func() {
		defer close(back)
		p.pass(client, db, func(b []byte) { p.Received.Add(int64(len(b))) })
		client.Close()
	}()
	count := (&counter{queries: &p.Queries}).read
	p.pass(db, client, func(b []byte) {
		count(b)
		if !bytes.Contains(b, []byte("commit\x00")) {
			return
		}
		if p.BeforeCommit.Load() > 0 {
			p.BeforeCommit.Add(-1)
			db.Close()
			client.Close()
		} else if p.AfterCommit.Load() > 0 {
			p.AfterCommit.Add(-1)
			client.Close()
			time.AfterFunc(20*time.Millisecond, func() { db.Close() })
		}
	})
	time.Sleep(20 * time.Millisecond) // so that Postgres gets all of it
	db.Close()
	<-back
}

// pass copies from one side to the other. What arrives while something is
// held back is only held back for its own time, as on a real line.
func (p *Proxy) pass(to io.Writer, from io.Reader, look func([]byte)) {
	type piece struct {
		data []byte
		at   time.Time
	}
	line := make(chan piece, 1024)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for next := range line {
			time.Sleep(time.Until(next.at))
			if p.silent.Load() {
				continue
			}
			if _, err := to.Write(next.data); err != nil {
				for range line {
				}
				return
			}
		}
	}()
	for {
		buf := make([]byte, 32<<10)
		n, err := from.Read(buf)
		if n > 0 {
			look(buf[:n])
			line <- piece{buf[:n], time.Now().Add(time.Duration(p.Trip.Load()) / 2)}
		}
		if err != nil {
			close(line)
			<-done
			return
		}
	}
}

// counter reads what the server sends to Postgres and counts what it then
// waits for: simple queries (Q) and the end of each prepared one (S).
type counter struct {
	queries *atomic.Int64
	rest    bytes.Buffer
	started bool
}

func (c *counter) read(b []byte) {
	c.rest.Write(b)
	for {
		b := c.rest.Bytes()
		head := 5
		if !c.started {
			head = 4 // the first messages have no type
		}
		if len(b) < head {
			return
		}
		size := int(binary.BigEndian.Uint32(b[head-4:])) + head - 4
		if len(b) < size {
			return
		}
		if !c.started {
			// Asking for encryption comes before the real start.
			code := binary.BigEndian.Uint32(b[4:])
			c.started = code != 80877103 && code != 80877104
		} else if b[0] == 'Q' || b[0] == 'S' {
			c.queries.Add(1)
		}
		c.rest.Next(size)
	}
}
