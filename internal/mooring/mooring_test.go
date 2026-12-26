package mooring

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fake struct {
	State_ State //nolint:revive,staticcheck // the method has the name
	did    []string
	err    error
}

func (f *fake) State(context.Context) (State, error) { return f.State_, f.err }
func (f *fake) Open(context.Context) error           { f.did = append(f.did, "open"); return f.err }
func (f *fake) Join(_ context.Context, name, password string) error {
	f.did = append(f.did, "join "+name+" "+password)
	return f.err
}

func TestBothSides(t *testing.T) {
	at := filepath.Join(t.TempDir(), "ask")
	ln, err := net.Listen("unix", at)
	if err != nil {
		t.Skip(err) // a folder with a long name
	}
	f := &fake{State_: State{Cable: Adapter, Wifi: Open, Home: "Casa", Tried: "Café", Why: Password, Tries: 2, Near: []Network{{Name: "Casa", Bars: 3, Locked: true}, {Name: "Office", Bars: 1, Locked: true, Hard: true}}, Guest: true, Ends: time.Minute}}
	s := &http.Server{Handler: Handler(f), ReadHeaderTimeout: time.Second}
	go func() { _ = s.Serve(ln) }()
	defer s.Close()
	c, ctx := Dial(at), t.Context()
	if got, err := c.State(ctx); err != nil || !reflect.DeepEqual(got, f.State_) {
		t.Errorf("%+v, %v", got, err)
	}
	if err := errors.Join(c.Open(ctx), c.Join(ctx, "Casa del Sol", "correct horse"), c.Join(ctx, "Café", "")); err != nil {
		t.Error(err)
	}
	if want := []string{"open", "join Casa del Sol correct horse", "join Café "}; !reflect.DeepEqual(f.did, want) {
		t.Errorf("%q", f.did)
	}
	f.did, f.err = nil, errors.New("there is no Wi-Fi")
	if err := c.Open(ctx); err == nil || !strings.Contains(err.Error(), "there is no Wi-Fi") {
		t.Error(err)
	}
	if _, err := c.State(ctx); err == nil {
		t.Error("no error")
	}
	_ = s.Close()
	if _, err := c.State(ctx); err == nil {
		t.Error("nobody is there, and it doesn't say so")
	}
}

// A line in a name or a password would be a command of its own for the program that does the Wi-Fi.
func TestCheck(t *testing.T) {
	long := strings.Repeat("x", 100)
	for _, c := range []struct {
		name, password string
		want           error
	}{
		{"Casa", "correct horse", nil}, {"Casa", "", nil}, {"Casa", long[:63], nil}, {long[:32], long[:8], nil}, {"Café \"2\"\n", `"quote" \ é1`, nil},
		{"", "correct horse", ErrName}, {long[:33], "correct horse", ErrName},
		{"Casa", long[:7], ErrPassword}, {"Casa", long[:64], ErrPassword}, {"Casa", "12345678\nTERMINATE", ErrPassword}, {"Casa", "12345678\x00", ErrPassword}, {"Casa", "12345678\x7f", ErrPassword},
	} {
		if err := Check(c.name, c.password); !errors.Is(err, c.want) {
			t.Errorf("%q %q: %v", c.name, c.password, err)
		}
	}
}
