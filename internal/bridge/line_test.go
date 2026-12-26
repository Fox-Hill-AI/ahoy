package bridge

import (
	"crypto/x509"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// These tests join an old telephone, the Ahoy server and a real phone system.

var trusted *x509.CertPool

type pbx struct {
	t              *testing.T
	env            []string
	sip, tls, cert string
}

func newPBX(t *testing.T) *pbx {
	t.Helper()
	if _, err := os.Stat("/usr/sbin/asterisk"); err != nil {
		t.Skip("needs the package asterisk")
	}
	// Its own ports and place, because the tests of sipua have one, too.
	p := &pbx{t: t, env: append(os.Environ(), "AHOY_AST_RUN=/tmp/ahoy-ast2", "AHOY_AST_SIP_PORT=25070", "AHOY_AST_TLS_PORT=25071", "AHOY_AST_RTP_START=26200", "AHOY_AST_RTP_END=26399")}
	t.Cleanup(func() { p.do("stop") })
	for l := range strings.Lines(p.do("start")) {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		switch k {
		case "AHOY_AST_SIP":
			p.sip = v
		case "AHOY_AST_TLS":
			p.tls = v
		case "AHOY_AST_CA":
			p.cert = v
		}
	}
	if p.sip == "" {
		t.Fatal("Asterisk did not start")
	}
	return p
}

func (p *pbx) do(args ...string) string {
	c := exec.Command("../../test/asterisk/asterisk-fixture.sh", args...)
	c.Env = p.env
	b, _ := c.CombinedOutput()
	return string(b)
}

func (p *pbx) idle() {
	p.t.Helper()
	within(p.t, 5*time.Second, "the phone system to be free again", func() bool { return strings.Contains(p.do("cli", "core show channels count"), "0 active channels") })
}

// connect makes a line and waits until it is ready.
func (h *home) connect(more map[string]any) string {
	h.t.Helper()
	in := map[string]any{"name": "Home number", "rings": []string{}}
	for k, v := range more {
		in[k] = v
	}
	var out struct{ ID string }
	h.do("POST", "lines", in, &out)
	within(h.t, 8*time.Second, "the line", func() bool { s, _ := h.pbx.State(out.ID); return s != "connecting" })
	return out.ID
}

// number puts an ordinary number into a crew and gives the key that calls it.
func (h *home) number(person, name, number string) string {
	h.t.Helper()
	h.do("POST", "people/"+person+"/crew", map[string]any{"name": name, "number": number, "in": true, "out": true}, nil)
	key := ""
	_ = h.db.Do(func(tx *store.Tx) error {
		w, err := tx.World()
		for i, c := range w.Crew[person] {
			if c.Name == name {
				key = string(rune('1' + i))
			}
		}
		return err
	})
	if key == "" {
		h.t.Fatal(name + " is not in the crew")
	}
	return key
}

func TestAnOldPhoneAndAPhoneSystem(t *testing.T) {
	p := newPBX(t)
	h := newHome(t)
	june := h.child("June")
	line := h.connect(map[string]any{"server": p.sip, "user": "101", "password": "secret101", "rings": []string{june}})
	if s, why := h.pbx.State(line); s != "ready" {
		t.Fatalf("the line is %s: %s", s, why)
	}
	a := simline.New("kitchen")
	h.plug(a)
	h.adopt(a, june)

	// Out: what June says comes back.
	echo, tone, busy, wrong := h.number(june, "Echo", "600"), h.number(june, "Tone", "607"), h.number(june, "Busy Bee", "603"), h.number(june, "Nobody", "699")
	a.Say(high)
	a.Lift()
	hearsTone(t, a, "the dial tone", 350, 440)
	a.Dial(echo)
	hearsTone(t, a, "herself", 1000)
	time.Sleep(1200 * time.Millisecond)
	if s := media.Share(a.Heard(time.Second), 1000); s < .95 {
		t.Errorf("only %.3f of what comes back is June", s)
	}
	a.Hang()
	p.idle()

	// Out: the other side hangs up.
	a.Lift()
	a.Dial(tone)
	hearsTone(t, a, "the far side", 440)
	hears(t, a, "the end", bye)
	a.Hang()

	// Out: it doesn't work, and the phone says why.
	for key, why := range map[string]string{busy: protocol.WhyBusy, wrong: protocol.WhyNumber} {
		a.Forget()
		a.Lift()
		a.Dial(key)
		hears(t, a, why, words(why))
		a.Hang()
	}
	p.idle()

	// In, from somebody in the crew.
	h.number(june, "Aunt Rose", "(505) 555-0142")
	p.do("from", "aunt", "101", "600")
	within(t, 5*time.Second, "the bell", func() bool { c, on := a.Bell(); return on && c.Name == "Aunt Rose" })
	a.Lift()
	hearsTone(t, a, "herself", 1000)
	a.Hang()
	p.idle()

	// In, but she gives up.
	go p.do("from", "aunt", "101", "600")
	within(t, 5*time.Second, "the bell", func() bool { _, on := a.Bell(); return on })
	p.do("cli", "channel request hangup all")
	within(t, 5*time.Second, "the bell to stop", func() bool { _, on := a.Bell(); return !on })
	p.idle()

	// In, from a stranger: the phone stays quiet, and the caller is told at once.
	p.do("cli", "dialplan set global LAST_STATUS none")
	p.do("from", "stranger", "101", "600")
	within(t, 5*time.Second, "the stranger to be refused", func() bool { return !strings.Contains(p.do("cli", "dialplan show globals"), "LAST_STATUS=none") })
	if _, on := a.Bell(); on {
		t.Error("the phone rang for a stranger")
	}
	p.idle()
}

func TestAPhoneSystemWithEncryptionAndOneWithALaw(t *testing.T) {
	p := newPBX(t)
	pem, err := os.ReadFile(p.cert)
	if err != nil {
		t.Fatal(err)
	}
	trusted = x509.NewCertPool()
	trusted.AppendCertsFromPEM(pem)
	defer func() { trusted = nil }()

	h := newHome(t)
	june, theo := h.child("June"), h.child("Theo")
	safe := h.connect(map[string]any{"server": p.tls, "transport": "tls", "user": "103", "password": "secret103", "rings": []string{june}})
	if s, why := h.pbx.State(safe); s != "ready" {
		t.Fatalf("the line is %s: %s", s, why)
	}
	a := simline.New("kitchen")
	h.plug(a)
	h.adopt(a, june)
	a.Say(high)
	h.number(june, "Aunt Rose", "505-555-0142")
	key := h.number(june, "Echo", "600")
	a.Lift()
	a.Dial(key)
	hearsTone(t, a, "herself over the encrypted line", 1000)
	a.Hang()
	p.idle()
	p.do("from", "aunt", "103", "600")
	within(t, 5*time.Second, "the bell", func() bool { _, on := a.Bell(); return on })
	a.Lift()
	hearsTone(t, a, "herself again", 1000)
	a.Hang()
	p.idle()

	// The other one speaks A-law.
	h.do("DELETE", "lines/"+safe, struct{}{}, nil)
	other := h.connect(map[string]any{"server": p.sip, "user": "107", "password": "secret107", "rings": []string{june, theo}})
	if s, why := h.pbx.State(other); s != "ready" {
		t.Fatalf("the line is %s: %s", s, why)
	}
	a.Forget()
	a.Lift() // the number finds the new line
	a.Dial(key)
	hearsTone(t, a, "herself in A-law", 1000)
	time.Sleep(1200 * time.Millisecond)
	if s := media.Share(a.Heard(time.Second), 1000); s < .95 {
		t.Errorf("only %.3f of what comes back is June", s)
	}
	a.Hang()
	p.idle()
}

func TestALineSaysWhatIsWrong(t *testing.T) {
	p := newPBX(t)
	h := newHome(t)
	for _, x := range []struct {
		in   map[string]any
		says string
	}{
		{map[string]any{"server": p.sip, "user": "101", "password": "wrong"}, "Check the user name and the password"},
		{map[string]any{"server": p.tls, "transport": "tls", "user": "103", "password": "secret103"}, "certificate"},
		{map[string]any{"server": "127.0.0.1:9", "transport": "tcp", "user": "101", "password": "x"}, "doesn’t answer"},
	} {
		id := h.connect(x.in)
		if s, why := h.pbx.State(id); s != "error" || !strings.Contains(why, x.says) {
			t.Errorf("%v: the line is %q and says %q", x.in, s, why)
		}
	}
	// Putting it right is enough.
	id := h.connect(map[string]any{"server": p.sip, "user": "101", "password": "wrong"})
	h.do("PATCH", "lines/"+id, map[string]any{"password": "secret101"}, nil)
	within(t, 8*time.Second, "the line to work", func() bool { s, _ := h.pbx.State(id); return s == "ready" })
}
