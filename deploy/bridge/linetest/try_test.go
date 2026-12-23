package main

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Fox-Hill-AI/ahoy/line"
)

// hand is a phone that writes down what is done to it.
type hand struct {
	events chan line.Event
	mu     sync.Mutex
	since  time.Time
	done   []string
}

func (h *hand) note(s string, a ...any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.done = append(h.done, fmt.Sprintf("%.0fs %s", time.Since(h.since).Seconds(), fmt.Sprintf(s, a...)))
}
func (h *hand) ID() string                { return "x" }
func (h *hand) Events() <-chan line.Event { return h.events }
func (h *hand) Audio() <-chan []byte      { return nil }
func (h *hand) Play([]byte)               {}
func (h *hand) Talk([]byte)               {}
func (h *hand) Flush()                    {}
func (h *hand) Queued() time.Duration     { return 0 }
func (h *hand) Close() error              { return nil }
func (h *hand) Ring(c line.Caller)        { h.note("ring %d", c.Pattern) }
func (h *hand) StopRing()                 { h.note("stop") }
func (h *hand) Release()                  { h.note("release") }

func TestTry(t *testing.T) {
	for what, x := range map[string]struct{ do, done, says string }{ // L lift, A answer, H hang, X lost, B busy, a number waits
		"a ring that nobody takes":               {"L3H 60", "2s ring 3, 22s stop", "You pressed 3. Hang up now, and the phone rings."},
		"a ring that is answered":                {"L1H 3 A 60 H 60", "2s ring 1", "You picked up."},
		"the last key counts":                    {"L12H 3 A", "2s ring 2", "rings in two seconds"},
		"seven rings nothing":                    {"L7H 60", "", "You pressed 7."},
		"six ends the call":                      {"L6 5 H 60", "4s release", "If the handset is still up, put it down."},
		"six ends only this call":                {"L16H 1 L 60", "", "The handset is up."},
		"a new lift comes before the ring":       {"L4H 1 LH 60", "", "The handset is down."},
		"the adapter goes away before":           {"L4HX 60", "", "The adapter is gone."},
		"zero is an echo":                        {"L0 5 H 60", "", "After ten beeps you hear yourself."},
		"the handset is up while it has to ring": {"L1H 2 B", "2s ring 1", "because the handset is up."},
	} {
		t.Run(what, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := &hand{events: make(chan line.Event), since: time.Now()}
				var out strings.Builder
				end := make(chan bool)
				go func() { try(h, &out, false); close(end) }()
				for _, w := range strings.Fields(x.do) {
					var s int
					if n, _ := fmt.Sscanf(w, "%d", &s); n == 1 {
						time.Sleep(time.Duration(s)*time.Second + 100*time.Millisecond)
						continue
					}
					for _, c := range []byte(w) {
						e := line.Event{Kind: line.Digit, Digit: c}
						if k, ok := map[byte]line.Kind{'L': line.Lift, 'A': line.Answer, 'H': line.Hang, 'X': line.Lost}[c]; ok {
							e = line.Event{Kind: k}
						} else if c == 'B' {
							e = line.Event{Kind: line.RingFailed, Why: "busy"}
						}
						h.events <- e
					}
				}
				close(h.events)
				<-end
				synctest.Wait()
				if got := strings.Join(h.done, ", "); got != x.done {
					t.Errorf("%q, not %q", got, x.done)
				}
				if !strings.Contains(out.String(), x.says) {
					t.Errorf("no %q in\n%s", x.says, &out)
				}
			})
		})
	}
}
