package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
	_ "time/tzdata"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

// family is a small neighborhood: Juniper and her dad and gran in one home,
// Milo and his mum in another. Juniper and Milo are friends.
type family struct {
	t                             *testing.T
	s                             *Server
	juniper, dad, gran, milo, mum store.Person
}

func newFamily(t *testing.T, cfg Config) *family {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	cfg.DB = db
	f := &family{t: t, s: New(cfg)}
	t.Cleanup(func() { f.s.close(); _ = db.Close() })
	kid := func(home, name string) store.Person {
		return store.Person{ID: name, HomeID: home, Name: name, Flag: nextFlag(1), Rules: rules.Default(), TakesMessages: true}
	}
	grown := func(home, name string, captain bool) store.Person {
		return store.Person{ID: name, HomeID: home, Name: name, Flag: nextFlag(2), Grown: true, Captain: captain, Rules: rules.AlwaysOpen(), TakesMessages: true}
	}
	f.juniper, f.dad, f.gran = kid("a", "Juniper"), grown("a", "Dad", true), grown("a", "Gran", false)
	f.milo, f.mum = kid("b", "Milo"), grown("b", "Mum", true)
	f.do(func(tx *store.Tx) error {
		for _, h := range []string{"a", "b"} {
			if err := tx.AddHome(store.Home{ID: h, Name: "Home " + h, TZ: "UTC", KeepLog: 30, KeepMessages: 30}); err != nil {
				return err
			}
		}
		for _, p := range []store.Person{f.dad, f.juniper, f.gran, f.mum, f.milo} {
			if err := tx.AddPerson(p); err != nil {
				return err
			}
			if err := tx.AddDevice(store.Device{ID: p.ID + "-1", PersonID: p.ID, Name: "phone", Kind: "app"}, p.ID+"-1"); err != nil {
				return err
			}
		}
		for _, e := range []struct {
			a, b   store.Person
			always bool
		}{{f.juniper, f.dad, true}, {f.juniper, f.gran, true}, {f.juniper, f.milo, false}, {f.milo, f.mum, true}} {
			if err := befriend(tx, e.a, e.b, e.always); err != nil {
				return err
			}
		}
		return nil
	})
	return f
}

func (f *family) do(change func(*store.Tx) error) {
	f.t.Helper()
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	if err := f.s.save("test", change); err != nil {
		f.t.Fatal(err)
	}
}

// steer sends a request from somebody's phone, without a network in between.
func (f *family) steer(who store.Person, method, path string, body any, want int) answer {
	f.t.Helper()
	j, _ := json.Marshal(body)
	r, w := httptest.NewRequest(method, path, bytes.NewReader(j)), httptest.NewRecorder()
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+who.ID+"-1")
	f.s.Handler().ServeHTTP(w, r)
	if w.Code != want {
		f.t.Fatalf("%s %s: %d %s, want %d", method, path, w.Code, w.Body, want)
	}
	var a answer
	_ = json.Unmarshal(w.Body.Bytes(), &a)
	return a
}

func (a answer) num(k string) int { n, _ := a[k].(float64); return int(n) }

// helm is what a captain sees.
func (f *family) helm(who store.Person) *protocol.Helm {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	return f.s.helmView(f.s.world().People[who.ID], who.ID+"-1")
}

// tester is a phone in a test. It remembers what the server told it.
type tester struct {
	f    *family
	p    *phone
	who  store.Person
	got  []protocol.Down
	call string
}

func (f *family) phone(who store.Person, device string) *tester {
	t := &tester{f: f, who: who}
	t.p = &phone{device: store.Device{ID: device, PersonID: who.ID}, person: who.ID, home: who.HomeID, kick: func() {}}
	t.p.send = func(m protocol.Down) {
		if m.Type == protocol.PhoneIs || m.Type == protocol.HelmIs {
			return
		}
		if m.Call != "" {
			t.call = m.Call
		}
		t.got = append(t.got, m)
	}
	f.s.attach(t.p)
	t.up(protocol.Up{Type: protocol.Hello, Tab: "tab-" + device})
	return t
}

func (t *tester) up(m protocol.Up) { t.f.s.handle(t.p, m) }
func (t *tester) say(kind string)  { t.up(protocol.Up{Type: kind, Call: t.call}) }
func (t *tester) media(state string) {
	t.up(protocol.Up{Type: protocol.Media, Call: t.call, State: state})
}

func (t *tester) dial(to store.Person) {
	c, ok := t.f.s.mustWorld().Knows(t.who.ID, to.ID)
	if !ok {
		t.f.t.Fatalf("%s does not know %s", t.who.Name, to.Name)
	}
	t.up(protocol.Up{Type: protocol.Dial, Ref: "r", To: &protocol.Target{Contact: c.ID}})
}

func (s *Server) mustWorld() *store.World {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.world()
}

// last returns and forgets everything heard so far, but checks the newest kind.
func (t *tester) last(kind string) protocol.Down {
	t.f.t.Helper()
	t.f.s.mu.Lock()
	defer t.f.s.mu.Unlock()
	if len(t.got) == 0 {
		t.f.t.Fatalf("%s heard nothing, want %q", t.who.Name, kind)
	}
	m := t.got[len(t.got)-1]
	if m.Type != kind {
		t.f.t.Fatalf("%s heard %q (%s %s), want %q", t.who.Name, m.Type, m.Why, m.Say, kind)
	}
	t.got = nil
	return m
}

func (t *tester) quiet() {
	t.f.t.Helper()
	t.f.s.mu.Lock()
	defer t.f.s.mu.Unlock()
	if len(t.got) > 0 {
		t.f.t.Fatalf("%s heard %q (%s), want nothing", t.who.Name, t.got[0].Type, t.got[0].Why)
	}
}

// advance moves the fake clock. Sleep alone doesn't synchronize the test
// phones with the timers that write to their inboxes.
func advance(d time.Duration) {
	synctest.Wait()
	time.Sleep(d)
	synctest.Wait()
}

// afternoon moves the test's clock to Wednesday 5 January 2000, 4 pm.
func afternoon() { advance(4*24*time.Hour + 16*time.Hour) }

func (f *family) log() []store.Call {
	var list []store.Call
	f.do(func(tx *store.Tx) (err error) { list, err = tx.Calls("a", time.Time{}, 50); return err })
	return list
}

// talk puts two phones in a running call.
func talk(from, to *tester) {
	from.dial(to.who)
	to.last(protocol.Ring)
	to.say(protocol.Answer)
	to.media("connected")
	from.media("connected")
	from.last(protocol.Live)
	to.last(protocol.Live)
}

func TestACall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{ICE: func(string) []protocol.ICEServer { return []protocol.ICEServer{{URLs: []string{"stun:x"}}} }})
		afternoon()
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		j.dial(f.milo)
		if c := j.last(protocol.Calling); c.State != "trying" || c.Peer.Name != "Milo" || c.Ref != "r" {
			t.Errorf("caller heard %+v", c)
		}
		if r := m.last(protocol.Ring); r.Peer.Name != "Juniper" {
			t.Errorf("callee sees %+v", r.Peer)
		}
		m.media("ringing")
		if c := j.last(protocol.Calling); c.State != "ringing" {
			t.Errorf("state %q, want ringing", c.State)
		}
		m.say(protocol.Answer)
		a, b := j.last(protocol.Join), m.last(protocol.Join)
		if a.Offer || !b.Offer || len(a.ICE) != 1 {
			t.Errorf("the phone that answers makes the offer: caller %+v callee %+v", a, b)
		}
		m.up(protocol.Up{Type: protocol.Signal, Call: m.call, Signal: &protocol.SignalData{Kind: "offer", SDP: "sdp", Round: b.Round}})
		if s := j.last(protocol.Signal); s.Signal.SDP != "sdp" {
			t.Errorf("signal %+v", s.Signal)
		}
		m.media("connected")
		m.quiet()
		j.media("connected")
		if l := j.last(protocol.Live); l.Limit != 30*60 {
			t.Errorf("limit %d s, want the 30 minutes friends get", l.Limit)
		}
		m.last(protocol.Live)
		advance(90 * time.Second)
		j.up(protocol.Up{Type: protocol.Sound, Call: j.call, Sound: "horn"})
		if s := m.last(protocol.Sound); s.Sound != "horn" {
			t.Errorf("sound %q", s.Sound)
		}
		j.say(protocol.HangUp)
		if s := m.last(protocol.Stop); s.Why != protocol.WhyHungUp {
			t.Errorf("why %q", s.Why)
		}
		if l := f.log(); len(l) != 1 || l[0].Seconds != 90 {
			t.Errorf("log %+v", l)
		}
		if used := f.s.friendTimeOf(f.juniper); used != 90*time.Second {
			t.Errorf("friend time %v, want 90 s", used)
		}
	})
}

func (s *Server) friendTimeOf(p store.Person) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.friendTime(p)
}

func TestStrangersNeverRing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		m, d := f.phone(f.mum, "mum"), f.phone(f.dad, "dad")
		j := f.phone(f.juniper, "j1")
		juniperDad, _ := f.s.mustWorld().Knows(f.juniper.ID, f.dad.ID)
		// Mum has never met Dad. She guesses the id of somebody else's contact.
		for _, to := range []protocol.Target{{Contact: juniperDad.ID}, {Contact: "Dad"}, {Digits: "5550142"}, {Digits: "9"}, {}} {
			m.up(protocol.Up{Type: protocol.Dial, To: &to})
			if r := m.last(protocol.Refused); r.Why != string(rules.NotInCrew) {
				t.Errorf("%+v: why %q", to, r.Why)
			}
		}
		d.quiet()
		j.quiet()
	})
}

func TestTheOtherFamilyDecidesToo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		f.do(func(tx *store.Tx) error {
			p, _ := tx.Person(f.milo.ID)
			p.Rules.HushUntil = time.Now().Add(time.Hour)
			return tx.SavePerson(p)
		})
		j.dial(f.milo)
		r := j.last(protocol.Refused)
		if r.Why != protocol.WhyTheirRest || r.Until != nil || r.Message != messageLong {
			t.Errorf("another family's hours stay private, but a message is fine: %+v", r)
		}
		m.quiet()
		// Milo's family takes its yes back.
		f.do(func(tx *store.Tx) error {
			c, err := tx.ContactOf(f.milo.ID, f.juniper.ID)
			if err != nil {
				return err
			}
			return tx.DeleteContact(c.ID)
		})
		j.dial(f.milo)
		if r := j.last(protocol.Refused); r.Why != string(rules.NotYet) || r.Message != 0 {
			t.Errorf("got %+v", r)
		}
		m.quiet()
	})
}

func TestBedtime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		advance(4*24*time.Hour + 21*time.Hour) // 9 pm on a school night
		j, g, m := f.phone(f.juniper, "j1"), f.phone(f.gran, "g1"), f.phone(f.milo, "m1")
		m.dial(f.juniper)
		if r := m.last(protocol.Refused); r.Why != string(rules.ClosedHour) || r.Say != "It’s night. You can call Juniper tomorrow at 7 am." {
			t.Errorf("got %q %q", r.Why, r.Say)
		}
		j.quiet()
		talk(g, j)
		advance(3 * time.Hour)
		j.quiet() // gran has no limit
		g.say(protocol.HangUp)
		j.last(protocol.Stop)
	})
}

func TestTimeRunsOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		talk(j, m)
		advance(29*time.Minute + time.Second)
		if w := j.last(protocol.Warn); w.Limit < 59 || w.Limit > 61 {
			t.Errorf("warned with %d s left", w.Limit)
		}
		m.last(protocol.Warn)
		more := func(who store.Person) int {
			return f.steer(who, "POST", "/api/v1/calls/"+j.call+"/more", answer{"minutes": 5}, 200).num("seconds")
		}
		if n := more(f.dad); n != 0 {
			t.Errorf("one family gave %d s although the other's limit is up", n)
		}
		m.quiet()
		if n := more(f.mum); n != 300 {
			t.Errorf("both families gave five minutes: %d s", n)
		}
		if l := m.last(protocol.Live); l.Limit < 350 || l.Limit > 361 {
			t.Errorf("five more minutes gives %d s", l.Limit)
		}
		j.last(protocol.Live)
		advance(4 * time.Minute)
		j.quiet()
		advance(3 * time.Minute)
		for _, p := range []*tester{j, m} {
			if s := p.last(protocol.Stop); s.Why != protocol.WhyTimeUp || s.Say == "" {
				t.Errorf("got %+v", s)
			}
		}
	})
}

func TestNobodyAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j := f.phone(f.juniper, "j1")
		j.dial(f.milo)
		if s := j.last(protocol.Stop); s.Why != protocol.WhyOffline || s.Message != messageLong {
			t.Errorf("a phone that is off: %+v", s)
		}
		m := f.phone(f.milo, "m1")
		m.quiet()
		j.dial(f.milo)
		m.last(protocol.Ring)
		advance(ringFor + time.Second)
		if s := j.last(protocol.Stop); s.Why != protocol.WhyNoAnswer {
			t.Errorf("got %+v", s)
		}
		m.last(protocol.Stop)
		if len(f.s.calls) != 0 {
			t.Error("the call is still there")
		}
		m.say(protocol.Answer) // too late
		if s := m.last(protocol.Stop); s.Why != protocol.WhyHungUp {
			t.Errorf("a late answer hears %+v", s)
		}
	})
}

func TestTwoPhonesOnePerson(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, kitchen, hall := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1"), f.phone(f.milo, "m2")
		j.dial(f.milo)
		kitchen.last(protocol.Ring)
		hall.last(protocol.Ring)
		kitchen.say(protocol.Answer)
		if s := hall.last(protocol.Stop); s.Why != protocol.WhyElsewhere {
			t.Errorf("the other phone hears %q", s.Why)
		}
		hall.say(protocol.HangUp) // must not end a call it is not in
		hall.say(protocol.Answer)
		kitchen.last(protocol.Join)
		if len(f.s.calls) != 1 {
			t.Fatal("the call has gone")
		}
		kitchen.media("connected")
		j.media("connected")
		// Milo is on a call now, so his gran-equivalent hears busy.
		mum := f.phone(f.mum, "mum")
		mum.dial(f.milo)
		if s := mum.last(protocol.Stop); s.Why != protocol.WhyBusy {
			t.Errorf("got %q", s.Why)
		}
		hall.dial(f.mum)
		if r := hall.last(protocol.Refused); r.Why != protocol.WhyBusy {
			t.Errorf("one person, one call: got %q", r.Why)
		}
	})
}

func TestNotNow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, kitchen, hall := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1"), f.phone(f.milo, "m2")
		j.dial(f.milo)
		kitchen.last(protocol.Ring)
		hall.last(protocol.Ring)
		hall.say(protocol.HangUp)
		kitchen.last(protocol.Stop)
		if s := j.last(protocol.Stop); s.Why != protocol.WhyDeclined || s.Message == 0 {
			t.Errorf("got %+v", s)
		}
		j.dial(f.milo)
		kitchen.last(protocol.Ring)
		j.say(protocol.HangUp) // the caller changes their mind
		if s := kitchen.last(protocol.Stop); s.Why != protocol.WhyHungUp {
			t.Errorf("got %+v", s)
		}
	})
}

func TestDadsPhoneRingsAlong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		f.do(func(tx *store.Tx) error {
			p, _ := tx.Person(f.juniper.ID)
			p.AlsoRing = true
			return tx.SavePerson(p)
		})
		j, d, m := f.phone(f.juniper, "j1"), f.phone(f.dad, "d1"), f.phone(f.milo, "m1")
		m.dial(f.juniper)
		j.last(protocol.Ring)
		if r := d.last(protocol.Ring); r.For == nil || r.For.Name != "Juniper" || r.Peer.Name != "Milo" {
			t.Errorf("dad sees %+v for %+v", r.Peer, r.For)
		}
		d.say(protocol.HangUp) // dad says not now for himself; Juniper's phone rings on
		j.quiet()
		j.say(protocol.Answer)
		j.last(protocol.Join)
		m.last(protocol.Join)
		m.say(protocol.HangUp)
		j.got, m.got, d.got = nil, nil, nil

		m.dial(f.juniper)
		j.last(protocol.Ring)
		d.last(protocol.Ring)
		d.say(protocol.Answer)
		j.last(protocol.Stop)
		m.last(protocol.Join)
		d.media("connected")
		m.media("connected")
		advance(time.Minute)
		d.say(protocol.HangUp)
		if used := f.s.friendTimeOf(f.juniper); used != 0 {
			t.Errorf("dad's talk used %v of Juniper's friend time", used)
		}
	})
}

func TestHelpRingsEveryCaptain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		advance(4*24*time.Hour + 2*time.Hour) // two in the morning
		f.do(func(tx *store.Tx) error {
			p, _ := tx.Person(f.juniper.ID)
			p.Rules.HushUntil = time.Now().Add(time.Hour)
			return tx.SavePerson(p)
		})
		j, d, g := f.phone(f.juniper, "j1"), f.phone(f.dad, "d1"), f.phone(f.gran, "g1")
		j.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Help: true}})
		if r := d.last(protocol.Ring); !r.Peer.Help {
			t.Error("dad should see that this is a call for help")
		}
		g.quiet() // a guest is not in charge
		d.say(protocol.Answer)
		j.last(protocol.Join)

		// A second phone doesn't break that off.
		k := f.phone(f.juniper, "j2")
		k.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Help: true}})
		if r := k.last(protocol.Refused); r.Why != protocol.WhyBusy {
			t.Errorf("got %+v", r)
		}
	})
}

// A call on another phone may be somebody else's, or one that lost its network a moment ago.
func TestHelpComesBeforeAnotherCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		tablet, kitchen, m, d := f.phone(f.juniper, "j1"), f.phone(f.juniper, "j2"), f.phone(f.milo, "m1"), f.phone(f.dad, "d1")
		help := func() {
			t.Helper()
			kitchen.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Help: true}})
			if r := d.last(protocol.Ring); !r.Peer.Help {
				t.Error("dad should see that this is a call for help")
			}
		}

		// Whoever talks to Milo goes on with that.
		talk(tablet, m)
		tablet.got, m.got = nil, nil
		help()
		tablet.quiet()
		m.quiet()

		// The phone lost its network and doesn't know that this is still going on. It may ask again.
		help()
		if len(f.s.calls) != 2 {
			t.Errorf("%d calls", len(f.s.calls))
		}

		// So may an app that was closed and opened again. It doesn't get the call back, because it has another tab.
		kitchen.p.tab = "before"
		kitchen = f.phone(f.juniper, "j2")
		help()
		if len(f.s.calls) != 2 {
			t.Errorf("%d calls after a restart", len(f.s.calls))
		}
		kitchen.say(protocol.HangUp)
		tablet.say(protocol.HangUp)

		// Dad's phone would not show the call for help while he talks to her, so that ends first.
		talk(tablet, d)
		d.got = nil
		kitchen.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Help: true}})
		if len(d.got) < 2 || d.got[0].Type != protocol.Stop || d.got[1].Type != protocol.Ring {
			t.Errorf("dad got %+v", d.got)
		}
		tablet.last(protocol.Stop)
		kitchen.say(protocol.HangUp)

		// Nobody rings for a captain who is alone, so nothing has to end.
		mum, hall := f.phone(f.mum, "mum1"), f.phone(f.mum, "mum2")
		talk(mum, m)
		mum.got, m.got = nil, nil
		hall.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Help: true}})
		hall.last(protocol.Stop)
		mum.quiet()
		m.quiet()
	})
}

func TestNo911(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		advance(4*24*time.Hour + 2*time.Hour)
		j, d := f.phone(f.juniper, "j1"), f.phone(f.dad, "d1")
		j.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Digits: "9-1-1"}})
		if r := j.last(protocol.Refused); r.Why != protocol.WhyEmergency || r.Say != "This phone can’t call 911. Find a grown-up or another phone." {
			t.Errorf("got %+v", r)
		}
		if b := d.last(protocol.Bell); b.Say != "Juniper tried to call 911. This phone can’t." {
			t.Errorf("dad hears %q", b.Say)
		}
	})
}

func TestAPhoneDropsOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		talk(j, m)
		f.s.detach(m.p)
		advance(10 * time.Second)
		j.quiet()
		back := f.phone(f.milo, "m1") // same phone, same tab
		if d := back.last(protocol.Join); !d.Offer {
			t.Errorf("the phone that came back should make a new offer: %+v", d)
		}
		j.last(protocol.Join)
		back.media("connected")
		j.media("connected")
		advance(time.Minute)
		f.s.detach(back.p)
		advance(comeBackIn + time.Second)
		if s := j.last(protocol.Stop); s.Why != protocol.WhyLost {
			t.Errorf("got %+v", s)
		}
		if l := f.log(); len(l) != 1 || l[0].Seconds < 70 {
			t.Errorf("the time before the drop still counts: %+v", l)
		}
	})
}

// A phone that changes networks may be back before the server has noticed that its old connection is dead.
func TestAPhoneIsBackBeforeItWasMissed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		j.dial(f.milo)
		m.last(protocol.Ring)
		kicked := 0
		j.p.kick = func() { kicked++ }
		back := f.phone(f.juniper, "j1")
		if c := back.last(protocol.Calling); c.Call != j.call || c.Ref != "r" || c.Peer.Name != "Milo" || kicked != 1 {
			t.Errorf("the phone that came back heard %+v, and the old connection was closed %d times", c, kicked)
		}
		j.got = nil
		f.s.detach(j.p) // the server notices
		advance(comeBackIn + time.Second)
		m.quiet()
		m.say(protocol.Answer)
		j.quiet()
		if d := back.last(protocol.Join); d.Ref != "r" {
			t.Errorf("a phone that doesn't know the call yet can't tell that this is its own: %+v", d)
		}
		if d := m.last(protocol.Join); d.Ref != "" {
			t.Errorf("Milo's phone dialed nothing: %+v", d)
		}

		// Another tab of the same phone is another phone.
		other := &tester{f: f, who: f.juniper}
		other.p = &phone{device: back.p.device, person: back.p.person, home: back.p.home, kick: func() {}, send: func(m protocol.Down) {
			if m.Type == protocol.Join || m.Type == protocol.Calling {
				t.Errorf("another tab took the call: %+v", m)
			}
		}}
		f.s.attach(other.p)
		other.up(protocol.Up{Type: protocol.Hello, Tab: "another"})
		m.got = nil
		back.say(protocol.HangUp)
		m.last(protocol.Stop)
	})
}

// A phone that dials has left its last call, even when the server never heard that.
func TestAForgottenCallIsNotInTheWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m, d := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1"), f.phone(f.dad, "d1")
		j.dial(f.milo)
		m.last(protocol.Ring)
		j.got = nil
		j.up(protocol.Up{Type: protocol.Dial, Ref: "help", To: &protocol.Target{Help: true}})
		if s := m.last(protocol.Stop); s.Why != protocol.WhyHungUp {
			t.Errorf("Milo's phone heard %+v", s)
		}
		if c := j.last(protocol.Calling); c.Ref != "help" {
			t.Errorf("got %+v", c)
		}
		d.last(protocol.Ring)

		// It is back, and hears that a grown-up is being rung.
		back := f.phone(f.juniper, "j1")
		if c := back.last(protocol.Calling); c.Ref != "help" || !c.Peer.Help || c.Peer.Name != "A grown-up" {
			t.Errorf("got %+v %+v", c, c.Peer)
		}
	})
}

// A phone that was away in the moment when the sound connected hears that later.
func TestAPhoneMissesThatTheSoundIsThere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		talk(j, m)
		back := f.phone(f.juniper, "j1")
		back.last(protocol.Join)
		m.last(protocol.Join)
		back.media("connected")
		if l := back.last(protocol.Live); l.Limit != 30*60 {
			t.Errorf("got %+v", l)
		}
		m.media("connected")
		back.media("connected")
		back.quiet()
		m.quiet()
	})
}

// A phone that was away when its call ended asks about it, and hears why.
func TestAPhoneAsksAboutACallThatIsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j := f.phone(f.juniper, "j1")
		j.call = "gone"
		j.media("ringing")
		if s := j.last(protocol.Stop); s.Call != "gone" || s.Why != protocol.WhyLost || s.Say == "" {
			t.Errorf("got %+v", s)
		}
		j.say(protocol.Answer)
		if s := j.last(protocol.Stop); s.Why != protocol.WhyHungUp {
			t.Errorf("got %+v", s)
		}
		j.say(protocol.HangUp)
		j.quiet()
	})
}

func TestTheSoundBreaksMidCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		talk(j, m)
		advance(time.Minute)
		m.up(protocol.Up{Type: protocol.Media, Call: m.call, State: "failed", Round: 1})
		again := m.last(protocol.Join)
		if again.Round != 2 || !again.Offer {
			t.Errorf("got %+v", again)
		}
		j.last(protocol.Join)
		// What is left of the first round must not disturb the second.
		j.up(protocol.Up{Type: protocol.Media, Call: j.call, State: "failed", Round: 1})
		j.up(protocol.Up{Type: protocol.Signal, Call: j.call, Signal: &protocol.SignalData{Kind: "answer", SDP: "old", Round: 1}})
		m.quiet()
		j.up(protocol.Up{Type: protocol.Signal, Call: j.call, Signal: &protocol.SignalData{Kind: "answer", SDP: "new", Round: 2}})
		if s := m.last(protocol.Signal); s.Signal.SDP != "new" {
			t.Errorf("got %+v", s.Signal)
		}
	})
}

func TestSoundNeverConnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		j.dial(f.milo)
		m.say(protocol.Answer)
		m.media("connected")
		advance(connectIn + time.Second)
		if s := j.last(protocol.Stop); s.Why != protocol.WhyFailed || s.Say == "" {
			t.Errorf("got %+v", s)
		}
		m.last(protocol.Stop)
		if used := f.s.friendTimeOf(f.juniper); used != 0 {
			t.Errorf("a call without sound used %v", used)
		}
	})
}

func TestAWakingPhoneStartsToRing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		j.dial(f.milo)
		m.last(protocol.Ring)
		late := f.phone(f.milo, "m2")
		late.last(protocol.Ring)
		late.say(protocol.Answer)
		j.last(protocol.Join)
	})
}

// fakeTrunk stands in for the SIP side.
type fakeTrunk struct {
	number string
	line   string          // the one that was used last
	down   map[string]bool // lines that don't work
	up     func(protocol.Up)
	got    []protocol.Down
	again  []string // the lines that were to be connected anew
}

func (f *fakeTrunk) Dial(l store.Line, number string, up func(protocol.Up)) func(protocol.Down) {
	f.line, f.number, f.up = l.ID, number, up
	return func(m protocol.Down) { f.got = append(f.got, m) }
}
func (f *fakeTrunk) Lines([]store.Line) {}
func (f *fakeTrunk) Retry(id string)    { f.again = append(f.again, id) }
func (f *fakeTrunk) State(id string) (string, string) {
	if f.down[id] {
		return "error", "It doesn’t answer."
	}
	return "ready", ""
}

func TestLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		trunk := &fakeTrunk{}
		f := newFamily(t, Config{Trunk: trunk})
		f.do(func(tx *store.Tx) error {
			if err := tx.AddLine(store.Line{ID: "l", HomeID: "a", Name: "Phone company", Server: "sip.example.com", Transport: "udp", User: "u", Country: "1", Rings: []string{f.juniper.ID}}); err != nil {
				return err
			}
			return tx.AddContact(store.Contact{ID: "rose", OwnerID: f.juniper.ID, Number: "15055550142", LineID: "l", Name: "Aunt Rose", Grown: true, In: true, Out: true})
		})
		afternoon()
		j, d := f.phone(f.juniper, "j1"), f.phone(f.dad, "d1")

		// Out, by dialing the number without a country code.
		j.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Digits: "505-555-0142"}})
		if j.last(protocol.Calling); trunk.number != "15055550142" {
			t.Fatalf("dialed %q", trunk.number)
		}
		trunk.up(protocol.Up{Type: protocol.Media, State: "ringing"})
		if c := j.last(protocol.Calling); c.State != "ringing" {
			t.Errorf("got %+v", c)
		}
		trunk.up(protocol.Up{Type: protocol.HangUp, State: protocol.WhyBusy})
		if s := j.last(protocol.Stop); s.Why != protocol.WhyBusy || s.Say != "Aunt Rose is on another call." || s.Message != 0 {
			t.Errorf("got %+v", s)
		}

		// In, from a number in the crew.
		var line []protocol.Down
		up, err := f.s.FromLine("l", "+1 (505) 555-0142", "ROSE", func(m protocol.Down) { line = append(line, m) })
		if err != nil {
			t.Fatal(err)
		}
		if r := j.last(protocol.Ring); r.Peer.Name != "Aunt Rose" {
			t.Errorf("rings as %+v", r.Peer)
		}
		j.say(protocol.Answer)
		if line[len(line)-1].Type != protocol.Join {
			t.Errorf("the line heard %+v", line[len(line)-1])
		}
		up(protocol.Up{Type: protocol.HangUp})
		j.last(protocol.Stop)

		// In, from anybody else.
		if _, err := f.s.FromLine("l", "15055559999", "", func(protocol.Down) {}); err == nil {
			t.Error("a stranger's number got through")
		}
		if _, err := f.s.FromLine("l", "", "Aunt Rose", func(protocol.Down) {}); err == nil {
			t.Error("a hidden number got through on its name")
		}
		j.quiet()

		// 911 needs a line with a confirmed address, and then no rule stops it.
		j.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Digits: "911"}})
		j.last(protocol.Refused)
		d.got = nil
		f.do(func(tx *store.Tx) error {
			l, _ := tx.Line("l")
			l.Emergency = true
			if err := tx.SaveLine(l); err != nil {
				return err
			}
			p, _ := tx.Person(f.juniper.ID)
			p.Rules.HushUntil = time.Now().Add(time.Hour)
			return tx.SavePerson(p)
		})
		j.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Digits: "911"}})
		if j.last(protocol.Calling); trunk.number != "911" {
			t.Errorf("dialed %q", trunk.number)
		}
		d.last(protocol.Bell)

		// It breaks off, and the emergency center calls back from any number.
		trunk.up(protocol.Up{Type: protocol.HangUp})
		j.got, d.got = nil, nil
		back, err := f.s.FromLine("l", "15055550911", "", func(protocol.Down) {})
		if err != nil {
			t.Fatal("the emergency center can't call back:", err)
		}
		if r := j.last(protocol.Ring); !r.Peer.Help || r.Peer.Name != "15055550911" {
			t.Errorf("rings as %+v", r.Peer)
		}
		d.last(protocol.Ring)
		back(protocol.Up{Type: protocol.HangUp})
		advance(3 * time.Hour)
		if _, err := f.s.FromLine("l", "15055550911", "", func(protocol.Down) {}); err == nil {
			t.Error("hours later the number still gets through")
		}
	})
}

// 933 reads out the address that 911 gets. It works before 911 does, no rule
// stops it, and nobody's phone is alarmed.
func TestTheTestCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		trunk := &fakeTrunk{down: map[string]bool{"b": true}}
		f := newFamily(t, Config{Trunk: trunk})
		j, d := f.phone(f.juniper, "j1"), f.phone(f.dad, "d1")
		dial := func(p *tester, digits, line string) {
			trunk.line, trunk.number = "", ""
			p.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Digits: digits, Line: line}})
		}
		tested := func(id string) (at time.Time) {
			f.do(func(tx *store.Tx) error { l, err := tx.Line(id); at = l.Tested; return err })
			return at
		}

		dial(j, "933", "")
		if r := j.last(protocol.Refused); r.Why != string(rules.NotInCrew) {
			t.Errorf("without a line: %+v", r)
		}
		f.do(func(tx *store.Tx) error {
			for _, l := range []store.Line{{ID: "a", HomeID: "a"}, {ID: "b", HomeID: "a", Emergency: true, Address: "12 Harbor Street"}, {ID: "z", HomeID: "b"}} {
				l.Name, l.Server, l.Transport, l.User, l.Country = l.ID, "sip.example.com", "udp", "u", "1"
				if err := tx.AddLine(l); err != nil {
					return err
				}
			}
			p, _ := tx.Person(f.juniper.ID)
			p.Rules.HushUntil = time.Now().Add(time.Hour)
			return tx.SavePerson(p)
		})

		// The line that 911 would take is the one to test, unless somebody names another one. No hours stand in the way,
		// even if somebody has put the number in a crew.
		f.do(func(tx *store.Tx) error {
			return tx.AddContact(store.Contact{ID: "test", OwnerID: f.juniper.ID, Number: "933", LineID: "a", Name: "911 test", Out: true})
		})
		dial(j, "933", "")
		if c := j.last(protocol.Calling); trunk.line != "b" || trunk.number != "933" || c.Peer.Help {
			t.Errorf("line %q dials %q, %+v", trunk.line, trunk.number, c)
		}
		d.quiet() // no alarm for a test
		trunk.up(protocol.Up{Type: protocol.HangUp, State: protocol.WhyNumber})
		if s := j.last(protocol.Stop); s.Say != noTest {
			t.Errorf("a test call that failed says %q", s.Say)
		}
		if !tested("b").IsZero() {
			t.Error("a test call that failed counts")
		}
		dial(d, "933", "z")
		if d.last(protocol.Refused); trunk.line != "" {
			t.Errorf("dialed over the line %q of another family", trunk.line)
		}
		d.got = nil
		dial(d, "933", "a")
		d.last(protocol.Calling)
		if trunk.line != "a" {
			t.Errorf("dialed over the line %q", trunk.line)
		}
		trunk.up(protocol.Up{Type: protocol.Answer})
		if !tested("a").IsZero() {
			t.Error("counts before anybody could hear it")
		}
		trunk.up(protocol.Up{Type: protocol.Media, State: "connected"})
		d.media("connected")
		if d.last(protocol.Live); tested("a").IsZero() || !tested("b").IsZero() {
			t.Error("the test call wasn't noted")
		}
		advance(20 * time.Minute)
		d.say(protocol.HangUp)

		// Where the test line has another number, 933 still reaches it.
		f.do(func(tx *store.Tx) error { l, _ := tx.Line("a"); l.TestNumber = "15555550911"; return tx.SaveLine(l) })
		dial(d, "933", "a")
		if d.last(protocol.Calling); trunk.line != "a" || trunk.number != "15555550911" {
			t.Errorf("the test goes to %q over %q", trunk.number, trunk.line)
		}
		trunk.up(protocol.Up{Type: protocol.HangUp})
		// Somebody may answer there, so a kid can't stay for long.
		j.got = nil
		dial(j, "933", "a")
		j.last(protocol.Calling)
		trunk.up(protocol.Up{Type: protocol.Answer})
		trunk.up(protocol.Up{Type: protocol.Media, State: "connected"})
		j.media("connected")
		if l := j.last(protocol.Live); l.Limit != 300 {
			t.Errorf("a kid may talk for %d seconds", l.Limit)
		}
		j.say(protocol.HangUp)

		// With two lines for 911, it takes the one that works.
		f.do(func(tx *store.Tx) error { l, _ := tx.Line("a"); l.Emergency = true; return tx.SaveLine(l) })
		for range 5 {
			dial(j, "911", "")
			if j.last(protocol.Calling); trunk.line != "a" {
				t.Fatalf("911 went over the line %q", trunk.line)
			}
			trunk.up(protocol.Up{Type: protocol.HangUp})
		}

		// If both work, it takes the one whose address a captain has checked, and checked last.
		takes := func(why, want string, a, b time.Time) {
			f.do(func(tx *store.Tx) error {
				for id, at := range map[string]time.Time{"a": a, "b": b} {
					l, _ := tx.Line(id)
					if l.Confirmed = at; tx.SaveLine(l) != nil {
						return errors.New("not saved")
					}
				}
				return nil
			})
			dial(j, "911", "")
			if j.last(protocol.Calling); trunk.line != want {
				t.Errorf("%s: 911 went over the line %q", why, trunk.line)
			}
			trunk.up(protocol.Up{Type: protocol.HangUp})
		}
		now := time.Now()
		takes("only a works", "a", time.Time{}, now)
		trunk.down = nil
		takes("a has a wrong address", "b", time.Time{}, now)
		takes("a was checked before the move", "b", now.Add(-time.Hour), now)
		takes("b was checked before the move", "a", now, now.Add(-time.Hour))
		takes("nobody has checked either", "a", time.Time{}, time.Time{})

		// While no line works, no phone says that it can call 911.
		for _, down := range []map[string]bool{nil, {"a": true}, {"a": true, "b": true}} {
			trunk.down = down
			f.s.LineChanged()
			synctest.Wait()
			if v := f.s.phoneView(f.juniper, store.Device{}); !v.Emergency || v.EmergencyDown != (len(down) == 2) {
				t.Errorf("with %v out of order: %v, down %v", down, v.Emergency, v.EmergencyDown)
			}
		}
	})
}

// A handset that lies next to its telephone can't ring. The caller hears "busy",
// unless another phone of the same person rings.
func TestAPhoneThatCannotRing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		d, one, two := f.phone(f.dad, "d1"), f.phone(f.juniper, "j1"), f.phone(f.juniper, "j2")
		d.dial(f.juniper)
		one.last(protocol.Ring)
		two.last(protocol.Ring)
		one.media("busy")
		d.last(protocol.Calling)
		two.media("busy")
		if s := d.last(protocol.Stop); s.Why != protocol.WhyBusy {
			t.Errorf("Dad hears %+v", s)
		}
	})
}

// pushes remembers what was sent to browsers that are closed.
type pushes struct{ got chan string }

func (p pushes) PublicKey() string { return "key" }
func (p pushes) Send(_ context.Context, sub string, payload []byte, _ time.Duration, topic string) error {
	var m struct{ Kind, Title, Call string }
	_ = json.Unmarshal(payload, &m)
	if m.Call != topic {
		return errors.New("a call's pushes must share its topic")
	}
	p.got <- sub + ": " + m.Kind + ": " + m.Title
	return nil
}

func TestAClosedPhoneIsWoken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sent := pushes{make(chan string, 9)}
		f := newFamily(t, Config{Push: sent})
		f.do(func(tx *store.Tx) error {
			d, err := tx.Device("Gran-1")
			if err != nil {
				return err
			}
			d.Push = "gran"
			return tx.SaveDevice(d)
		})
		want := func(w string) {
			t.Helper()
			synctest.Wait()
			select {
			case got := <-sent.got:
				if got != w {
					t.Errorf("sent %q, want %q", got, w)
				}
			default:
				t.Errorf("nothing sent, want %q", w)
			}
		}
		j := f.phone(f.juniper, "Juniper-1")
		j.dial(f.gran)
		want("gran: ring: Juniper is calling")

		// She taps the notification, the app opens, and the phone rings.
		g := f.phone(f.gran, "Gran-1")
		g.last(protocol.Ring)
		g.say(protocol.Answer)
		g.last(protocol.Join)
		j.say(protocol.HangUp)
		f.s.detach(g.p)

		// Nobody comes.
		j.dial(f.gran)
		want("gran: ring: Juniper is calling")
		advance(ringFor + time.Second)
		want("gran: stop: Missed call from Juniper")
		if len(sent.got) > 0 {
			t.Errorf("one push too many: %q", <-sent.got)
		}
	})
}
