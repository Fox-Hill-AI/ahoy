package outside

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

// Somebody has just signed in: the page is gone, but Tailscale isn't through yet. If the box asked for a page now, it
// would begin another sign-in, with another key, and its address would never work.
func TestOneSignInAtATime(t *testing.T) {
	var asked atomic.Int32
	tailscale := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/localapi/v0/login-interactive" {
			asked.Add(1)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer tailscale.Close()
	v := &visit{Way: New(Config{Pretend: Pretend{Second: time.Second}}), lc: &local.Client{OmitAuth: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", tailscale.Listener.Addr().String())
	}}}
	step := func(url string, want int32) {
		t.Helper()
		if err := v.step(t.Context(), &ipnstate.Status{BackendState: ipn.NeedsLogin.String(), AuthURL: url}); err != nil {
			t.Fatal(err)
		}
		if n := asked.Load(); n != want {
			t.Fatalf("asked for a page %d times, not %d", n, want)
		}
	}
	step("", 1)
	step("", 1) // the page is on its way
	v.asked = v.asked.Add(-time.Hour)
	step("https://login.tailscale.com/a/1", 1) // somebody takes an hour to sign in
	step("", 1)                                // done
	v.page = v.page.Add(-time.Hour)
	step("", 2) // it came to nothing
}
