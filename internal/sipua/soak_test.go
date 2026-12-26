//go:build unix

package sipua

import (
	"os"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"
)

func cpu() time.Duration {
	var r syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return time.Duration(r.Utime.Nano() + r.Stime.Nano())
}

func TestSoak(t *testing.T) {
	if os.Getenv("SOAK") == "" {
		t.Skip("SOAK=1")
	}
	e := newEP(t, Config{})
	runtime.GC()
	g0, c0, t0 := runtime.NumGoroutine(), cpu(), time.Now()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 5 {
				c, r := dial(t, e, acct("101"), "600")
				play(c, 1000)
				time.Sleep(2 * time.Second)
				if Goertzel(r.last(4000), 1000) < 0.9 {
					t.Error("bad audio")
				}
				c.Hangup()
			}
		})
	}
	wg.Wait()
	el := time.Since(t0)
	t.Logf("100 calls, 20 at a time: CPU %.2f%% of one core per call (test tone, Goertzel and logging included)", 100*float64(cpu()-c0)/float64(el)/20)
	time.Sleep(36 * time.Second) // SIP transactions live up to 32 s after the call
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fds, _ := os.ReadDir("/proc/self/fd")
	t.Logf("goroutines %d -> %d, heap %d KiB, open files %d", g0, runtime.NumGoroutine(), m.HeapAlloc/1024, len(fds))
}
