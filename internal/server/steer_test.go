package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

func said(t *testing.T, list []protocol.Change, who, say string) {
	t.Helper()
	if !slices.ContainsFunc(list, func(c protocol.Change) bool { return c.Who == who && strings.HasPrefix(c.Say, say) }) {
		t.Errorf("nobody can read that %s %s: %+v", who, say, list)
	}
}

func (f *family) changes(home string) []protocol.Change {
	var out []protocol.Change
	f.do(func(tx *store.Tx) error {
		list, err := tx.Changes(home, 99)
		for _, c := range list {
			out = append(out, protocol.Change{Who: c.Who, Say: c.Say})
		}
		return err
	})
	return out
}

func (t *tester) heard(kind string) (m protocol.Down) {
	t.f.t.Helper()
	t.f.s.mu.Lock()
	defer t.f.s.mu.Unlock()
	for _, m := range t.got {
		if m.Type == kind {
			return m
		}
	}
	t.f.t.Fatalf("%s heard no %q: %+v", t.who.Name, kind, t.got)
	return m
}

func (t *tester) not(kind string) {
	t.f.t.Helper()
	t.f.s.mu.Lock()
	defer t.f.s.mu.Unlock()
	if slices.ContainsFunc(t.got, func(m protocol.Down) bool { return m.Type == kind }) {
		t.f.t.Fatalf("%s heard a %q: %+v", t.who.Name, kind, t.got)
	}
}

func TestHushDuringACall(t *testing.T) {
	hush := "/api/v1/people/Juniper/hush"
	for _, c := range []struct {
		how  string
		then func(*testing.T, *tester, *tester)
	}{
		{"", func(t *testing.T, j, m *tester) {
			for _, p := range []*tester{j, m} {
				if w := p.heard(protocol.Warn); w.Limit != 120 || w.Say == "" {
					t.Errorf("%s: %+v", p.who.Name, w)
				}
			}
			advance(119 * time.Second)
			j.not(protocol.Stop)
			advance(2 * time.Second)
			if s := m.last(protocol.Stop); s.Why != protocol.WhyTimeUp {
				t.Errorf("got %+v", s)
			}
		}},
		{"end", func(t *testing.T, j, m *tester) {
			if s := m.last(protocol.Stop); s.Why != protocol.WhyCaptain {
				t.Errorf("got %+v", s)
			}
		}},
		{"finish", func(t *testing.T, j, m *tester) {
			advance(23 * time.Minute)
			m.quiet()
			advance(2*time.Minute + time.Second) // the thirty minutes friends get still count
			m.last(protocol.Stop)
		}},
	} {
		synctest.Test(t, func(t *testing.T) {
			f := newFamily(t, Config{})
			afternoon()
			j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
			talk(j, m)
			advance(5 * time.Minute)
			f.steer(f.dad, "POST", hush, answer{"minutes": 60, "call": c.how}, 200)
			if b := j.heard(protocol.Bell); b.Why != "news" || b.Say != "Dad hushed your phone until 5:05 pm." {
				t.Errorf("Juniper reads %+v", b)
			}
			c.then(t, j, m)
			m.dial(f.juniper)
			m.last(protocol.Refused)
			j.got = nil
			j.dial(f.milo)
			if r := j.last(protocol.Refused); r.Why != string(rules.Hushed) {
				t.Errorf("hushed both ways: %+v", r)
			}
			said(t, f.changes("a"), "Dad", "hushed Juniper’s phone until ")
		})
	}
	// Gran gets through at any hour, so her call goes on.
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, g := f.phone(f.juniper, "j1"), f.phone(f.gran, "g1")
		talk(g, j)
		f.steer(f.dad, "POST", hush, answer{"minutes": 60, "call": "end"}, 200)
		advance(time.Hour)
		g.quiet()
	})
}

func TestOnlyFriendsAreHushed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		f.do(func(tx *store.Tx) error { // Gran is a grown-up with normal hours now
			c, err := tx.ContactOf("Juniper", "Gran")
			if err != nil {
				return err
			}
			c.Always = false
			return tx.SaveContact(c)
		})
		j, g, m := f.phone(f.juniper, "j1"), f.phone(f.gran, "g1"), f.phone(f.milo, "m1")
		f.steer(f.dad, "POST", "/api/v1/people/Juniper/hush", answer{"minutes": 60, "friends": true}, 200)
		m.dial(f.juniper)
		m.last(protocol.Refused)
		j.got = nil
		g.dial(f.juniper)
		j.last(protocol.Ring)
		g.say(protocol.HangUp)
		if n := person(t, f.helm(f.dad), "Juniper").Now; n.Hushed == nil || !n.Friends {
			t.Errorf("the Helm shows %+v", n)
		}
		f.steer(f.dad, "POST", "/api/v1/people/Juniper/hush", answer{"minutes": 60}, 200)
		g.dial(f.juniper)
		g.last(protocol.Refused)
		f.steer(f.dad, "POST", "/api/v1/people/Juniper/hush", answer{"minutes": 0}, 200)
		m.dial(f.juniper)
		j.last(protocol.Ring)
	})
}

func TestOpenForNow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		advance(4*24*time.Hour + 22*time.Hour) // ten in the evening, a school night
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		f.do(func(tx *store.Tx) error {
			return tx.AddAsk(store.Ask{ID: "q", PersonID: "Juniper", Kind: protocol.AskTime, Name: "Milo", Created: time.Now()})
		})
		f.steer(f.dad, "POST", "/api/v1/people/Juniper/open", answer{"minutes": 45}, 200)
		if b := j.last(protocol.Bell); b.Why != "yes" || b.Say != "Dad says yes: your whole crew can call until 10:45 pm." {
			t.Errorf("Juniper reads %+v", b)
		}
		if p := person(t, f.helm(f.dad), "Juniper"); p.Now.Open == nil || len(p.Asks) != 0 {
			t.Errorf("the Helm shows %+v %+v", p.Now, p.Asks)
		}
		j.dial(f.milo) // his family sleeps
		if r := j.last(protocol.Refused); r.Why != protocol.WhyTheirRest {
			t.Errorf("got %+v", r)
		}
		f.steer(f.mum, "POST", "/api/v1/people/Milo/open", answer{"minutes": 15}, 200)
		m.got = nil
		talk(j, m)
		advance(15*time.Minute + 2*time.Second)
		if s := j.last(protocol.Stop); s.Why != protocol.WhyTimeUp {
			t.Errorf("Milo had until 10:15: %+v", s)
		}

		// Closed again in the middle of a call.
		f.steer(f.mum, "POST", "/api/v1/people/Milo/open", answer{"minutes": 60}, 200)
		m.got = nil
		talk(j, m)
		f.steer(f.dad, "POST", "/api/v1/people/Juniper/open", answer{"minutes": 0}, 200)
		if w := m.last(protocol.Warn); w.Limit != 120 {
			t.Errorf("got %+v", w)
		}
		f.steer(f.dad, "POST", "/api/v1/people/Juniper/open", answer{"minutes": 5}, 200)
		if l := m.last(protocol.Live); l.Limit != 300 {
			t.Errorf("a new yes counts again: %+v", l)
		}
	})
}

func TestHelpThatNobodyHeard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		help := protocol.Up{Type: protocol.Dial, To: &protocol.Target{Help: true}}
		j := f.phone(f.juniper, "j1")
		j.up(help)
		if s := j.got[len(j.got)-1]; s.Say != "No grown-up’s phone is on right now. Go to a grown-up near you. The others will see that you pressed Help." {
			t.Errorf("Juniper reads %+v", s)
		}
		d := f.phone(f.dad, "d1")
		j.up(help)
		d.last(protocol.Ring)
		advance(2 * time.Minute)
		if s := j.last(protocol.Stop); s.Say != "Nobody could answer. Go to a grown-up near you, or try again. They’ll see that you pressed Help." {
			t.Errorf("Juniper reads %+v", s)
		}
		h := f.helm(f.dad)
		asks := person(t, h, "Juniper").Asks
		if len(asks) != 1 || asks[0].Kind != protocol.AskHelp {
			t.Fatalf("the Helm shows %+v", asks)
		}
		if len(h.Log) != 4 || !h.Log[0].Peer.Help {
			t.Errorf("the log shows %+v", h.Log)
		}
		f.steer(f.juniper, "DELETE", "/api/v1/me/asks/"+asks[0].ID, nil, 404)
		f.steer(f.dad, "DELETE", "/api/v1/asks/"+asks[0].ID, nil, 200)
		if b := j.last(protocol.Bell); b.Say != "Dad saw that you pressed Help." {
			t.Errorf("Juniper reads %+v", b)
		}
		// When somebody comes, there is nothing to say sorry for.
		j.up(help)
		d.say(protocol.Answer)
		j.say(protocol.HangUp)
		if asks := person(t, f.helm(f.dad), "Juniper").Asks; len(asks) != 0 {
			t.Errorf("the Helm shows %+v", asks)
		}
	})
}

func TestTheKidsOwnWishes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		j, m, d := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1"), f.phone(f.dad, "d1")
		w := f.s.mustWorld()
		milo, _ := w.Knows("Juniper", "Milo")
		dad, _ := w.Knows("Juniper", "Dad")

		f.steer(f.juniper, "PATCH", "/api/v1/me/crew/"+dad.ID, answer{"break": true}, 409)
		f.steer(f.milo, "PATCH", "/api/v1/me/crew/"+milo.ID, answer{"break": true}, 404)
		talk(m, j)
		f.steer(f.juniper, "PATCH", "/api/v1/me/crew/"+milo.ID, answer{"break": true}, 200)
		m.last(protocol.Stop)
		m.dial(f.juniper)
		if r := m.last(protocol.Refused); r.Say != "Juniper’s phone is resting. Try again later." {
			t.Errorf("Milo must not learn about the break: %+v", r)
		}
		if c := mate(t, person(t, f.helm(f.dad), "Juniper"), "Milo"); !c.Break {
			t.Error("the Helm doesn't show the break")
		}
		f.steer(f.juniper, "PATCH", "/api/v1/me/crew/"+milo.ID, answer{"break": false}, 200)

		f.steer(f.juniper, "POST", "/api/v1/me/rest", answer{"minutes": 60}, 200)
		m.dial(f.juniper)
		m.last(protocol.Refused)
		j.got = nil
		d.dial(f.juniper)
		j.last(protocol.Ring) // Dad gets through
		d.say(protocol.HangUp)
		j.got = nil
		j.dial(f.milo) // and calling out still works
		m.last(protocol.Ring)
		j.say(protocol.HangUp)
		advance(time.Hour)
		m.dial(f.juniper)
		j.last(protocol.Ring)
	})
}

func TestFriendMinutesWithoutALog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFamily(t, Config{})
		afternoon()
		f.steer(f.dad, "PATCH", "/api/v1/home", answer{"keepLog": 0}, 200)
		j, m := f.phone(f.juniper, "j1"), f.phone(f.milo, "m1")
		talk(j, m)
		advance(10 * time.Minute)
		j.say(protocol.HangUp)
		h := f.helm(f.dad)
		p := person(t, h, "Juniper")
		if len(h.Log) != 0 || p.Now.FriendMinutes != 50 || p.Friends[6] != 10 {
			t.Errorf("%d log lines, %d minutes left, week %v", len(h.Log), p.Now.FriendMinutes, p.Friends)
		}
	})
}

func TestTheLastYes(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	juniper := dad.child("Juniper")
	kim := v.browser()
	join := func() {
		kim.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("friend", juniper, "Leo"), "name": "Kim", "home": "Mill Lane", "child": "Leo"}, 200)
	}
	join()
	h := dad.helm()
	p := person(t, h, "Juniper")
	if len(p.Crew) != 1 || len(p.Asks) != 1 || p.Asks[0].Kind != protocol.AskMet || p.Asks[0].Home != "Mill Lane" || len(p.Asks[0].Digits) != 4 {
		t.Fatalf("Dad sees %+v and %+v", p.Crew, p.Asks)
	}
	leo := person(t, kim.helm(), "Leo")
	if c := mate(t, leo, "Juniper"); !c.Waiting || c.Digits != p.Asks[0].Digits || c.Can {
		t.Errorf("Kim sees %+v, Dad sees %s", c, p.Asks[0].Digits)
	}
	tablet := dad.pair(juniper, "app")
	w := tablet.open(false)
	defer w.close()
	if ph := w.until(protocol.PhoneIs).Phone; len(ph.Asks) != 0 || len(ph.Crew) != 1 {
		t.Errorf("Juniper sees %+v", ph)
	}
	for b, want := range map[*browser]int{tablet: 403, kim: 404} {
		b.do("POST", "/api/v1/asks/"+p.Asks[0].ID+"/yes", answer{}, want)
	}

	// Dad doesn't know who that is.
	dad.do("DELETE", "/api/v1/asks/"+p.Asks[0].ID, nil, 200)
	if c := person(t, kim.helm(), "Leo").Crew; len(c) != 1 {
		t.Errorf("Leo still has %+v", c)
	}
	if p := person(t, dad.helm(), "Juniper"); len(p.Asks) != 0 || len(p.Crew) != 1 {
		t.Errorf("Juniper has %+v", p)
	}

	// The next time he does.
	kim.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("friend", juniper, "Leo"), "person": leo.ID}, 200)
	dad.meet(juniper, "Leo")
	if m := w.when(func(m protocol.Down) bool { return m.Type == protocol.Bell }); m.Say != "Leo is in your crew now. You can call each other." {
		t.Errorf("Juniper reads %+v", m)
	}
	if c := mate(t, person(t, kim.helm(), "Leo"), "Juniper"); c.Waiting || c.Digits != "" {
		t.Errorf("Kim sees %+v", c)
	}
	dad.do("POST", "/api/v1/people/"+juniper+"/open", answer{"minutes": 10}, 200)
}

func TestTheHelmsCode(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	id := dad.child("Juniper")
	old := dad.pair(person(t, dad.helm(), "Dad").ID, "app") // Dad's other phone
	kid := dad.pair(id, "app")
	dad.do("PUT", "/api/v1/helm/code", answer{"code": "12"}, 400)
	dad.do("PUT", "/api/v1/helm/code", answer{"code": "4711"}, 200)
	if !dad.helm().Home.Code {
		t.Error("the phone that set the code is locked out")
	}

	w := old.open(true)
	defer w.close()
	if !w.until(protocol.PhoneIs).Phone.You.Locked {
		t.Error("the other phone doesn't know that it is locked")
	}
	old.do("POST", "/api/v1/people", answer{"name": "x"}, 423)
	old.do("GET", "/api/v1/log?before=1", nil, 423)
	old.do("DELETE", "/api/v1/devices/"+person(t, dad.helm(), "Juniper").Devices[0].ID, nil, 403)
	old.do("POST", "/api/v1/helm/open", answer{"code": "1234"}, 403)
	kid.do("POST", "/api/v1/helm/open", answer{"code": "4711"}, 404)
	said(t, v.changes("Dad"), "Somebody", "typed a wrong code")
	w.up(protocol.Up{Type: protocol.Ping})
	w.when(func(m protocol.Down) bool {
		if m.Type == protocol.HelmIs {
			t.Error("a locked phone gets the Helm")
		}
		return m.Type == protocol.Pong
	})
	old.do("POST", "/api/v1/helm/open", answer{"code": "4711"}, 200)
	w.until(protocol.HelmIs)
	old.do("PATCH", "/api/v1/home", answer{"name": "Harbor Farm"}, 200)

	// Somebody tries them all.
	v.s.limits.left = nil
	tries := 0
	for ; tries < 100 && old.code("POST", "/api/v1/helm/open", fmt.Sprintf(`{"code":"%04d"}`, tries)) != 429; tries++ {
	}
	if tries > 7 {
		t.Errorf("%d codes in a row", tries)
	}

	// It closes by itself.
	v.s.mu.Lock()
	for d := range v.s.opened {
		v.s.opened[d] = time.Now().Add(-openFor - time.Second)
	}
	v.s.mu.Unlock()
	v.s.limits.left = nil
	dad.do("POST", "/api/v1/people", answer{"name": "x"}, 423)

	// Forgotten? The link from the server itself takes the code off.
	token, _, err := CaptainLink(v.db, "Dad")
	if err != nil {
		t.Fatal(err)
	}
	b := v.browser()
	b.do("POST", "/api/v1/invite/use", answer{"token": token}, 200)
	if b.helm().Home.Code {
		t.Error("the code is still there")
	}
}

// changes is what the home of this captain can read about what was changed.
func (v *site) changes(captain string) []protocol.Change {
	var out []protocol.Change
	// Never take the server lock from inside the database transaction.
	people := v.s.mustWorld().People
	_ = v.db.Do(func(tx *store.Tx) error {
		homes := map[string]bool{}
		for _, p := range people {
			if p.Name == captain && !homes[p.HomeID] {
				homes[p.HomeID] = true
				list, _ := tx.Changes(p.HomeID, 99)
				for _, c := range list {
					out = append(out, protocol.Change{Who: c.Who, Say: c.Say})
				}
			}
		}
		return nil
	})
	return out
}

func TestTheFirstCaptainStays(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	eve := v.browser()
	eve.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("captain", "", "Eve"), "name": "Eve"}, 200)
	h := eve.helm()
	d := person(t, h, "Dad")
	if !d.Above || person(t, h, "Eve").Above || person(t, dad.helm(), "Eve").Above {
		t.Error("the Helm shows the wrong order")
	}
	eve.do("PATCH", "/api/v1/people/"+d.ID, answer{"captain": false}, 403)
	if err := v.db.Do(func(tx *store.Tx) error {
		return tx.AddMessage(store.Message{ID: "m", PersonID: d.ID, From: protocol.Peer{Name: "Leo"}, Mime: "audio/wav", Seconds: 1, Created: time.Now()}, wav(1))
	}); err != nil {
		t.Fatal(err)
	}
	eve.do("DELETE", "/api/v1/people/"+d.ID, nil, 403)
	dad.do("GET", "/api/v1/messages/m/sound", nil, 200) // it's still there
	eve.do("DELETE", "/api/v1/devices/"+d.Devices[0].ID, nil, 403)
	eve.do("POST", "/api/v1/invites", answer{"kind": "device", "person": d.ID}, 403)
	n := v.browser()
	code := n.do("POST", "/api/v1/pair", answer{}, 200)["code"]
	eve.do("POST", "/api/v1/pair/decide", answer{"code": code, "person": d.ID}, 403)
	eve.do("PATCH", "/api/v1/people/"+d.ID, answer{"name": "Dad."}, 200) // the rest is fine

	list := dad.do("GET", "/api/v1/changes", nil, 200)
	_ = list
	said(t, v.changes("Eve"), "Dad", "made a link that lets Eve use the Helm")
	dad.do("DELETE", "/api/v1/people/"+person(t, h, "Eve").ID, nil, 200)
}

func TestLinksOnTheWrongPhone(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	juniper, otto := dad.child("Juniper"), dad.child("Otto")
	tablet := dad.pair(juniper, "app")
	device := dad.invite("device", otto, "")
	for _, b := range []*browser{dad, tablet} {
		if a := b.do("POST", "/api/v1/invite/use", answer{"token": device}, 409); a["why"] != "signed-in" {
			t.Errorf("got %v", a)
		}
	}
	tablet.do("POST", "/api/v1/invite/use", answer{"token": device, "replace": true}, 200)
	w := tablet.open(false)
	defer w.close()
	if n := w.until(protocol.PhoneIs).Phone.You.Name; n != "Otto" {
		t.Errorf("the tablet is %s's now", n)
	}
	friend := dad.invite("friend", juniper, "Leo")
	in := answer{"token": friend, "name": "Kim", "home": "Mill Lane", "child": "Leo", "replace": true}
	dad.do("POST", "/api/v1/invite/use", in, 409)
	tablet.do("POST", "/api/v1/invite/use", in, 409)
	v.browser().do("POST", "/api/v1/invite/use", in, 200)
}

func TestStartingPoints(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	for name, start := range map[string]string{"Ada": "first", "Ben": "bigger", "Cal": "nearly", "Dot": "", "Eli": "nonsense"} {
		dad.do("POST", "/api/v1/people", answer{"name": name, "start": start}, 200)
	}
	h := dad.helm()
	for name, week := range map[string]int{"Ada": 30, "Ben": 60, "Cal": 120, "Dot": 60, "Eli": 60} {
		p := person(t, h, name)
		if p.Rules.WeekMinutes != week || p.PrivateMessages != (name == "Cal") || p.AlsoRing != (name != "Cal") {
			t.Errorf("%s starts with %+v", name, p)
		}
	}
}

func TestWhoHearsMessages(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	id := dad.child("Juniper")
	if err := v.db.Do(func(tx *store.Tx) error {
		return tx.AddMessage(store.Message{ID: "m", PersonID: id, From: protocol.Peer{Name: "Leo"}, Mime: "audio/wav", Seconds: 1, Created: time.Now()}, wav(1))
	}); err != nil {
		t.Fatal(err)
	}
	dad.do("GET", "/api/v1/messages/m/sound", nil, 200)
	dad.do("POST", "/api/v1/messages/m/heard", nil, 200)
	kid := dad.pair(id, "app").open(false)
	defer kid.close()
	m := kid.until(protocol.PhoneIs).Phone
	if len(m.Messages) != 1 || m.Messages[0].Listened != "Dad" || m.Messages[0].Heard || m.You.Private {
		t.Errorf("Juniper sees %+v", m.Messages)
	}
	dad.do("PATCH", "/api/v1/people/"+id, answer{"privateMessages": true}, 200)
	dad.do("GET", "/api/v1/messages/m/sound", nil, 404)
	dad.do("DELETE", "/api/v1/messages/m", nil, 404)
	if p := person(t, dad.helm(), "Juniper"); !p.PrivateMessages || len(p.Messages) != 0 {
		t.Errorf("the Helm shows %+v", p.Messages)
	}
	if m := kid.when(func(m protocol.Down) bool { return m.Type == protocol.PhoneIs && m.Phone.You.Private }); len(m.Phone.Messages) != 1 {
		t.Error("Juniper lost the message")
	}
}

func TestOlderCalls(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	id := dad.child("Juniper")
	start := time.Now().Add(-10 * time.Hour).Truncate(time.Millisecond)
	if err := v.db.Do(func(tx *store.Tx) error {
		for i := range 150 {
			if err := tx.AddCall(store.Call{ID: fmt.Sprint(i), FromID: id, To: protocol.Peer{Name: fmt.Sprint(i)}, Started: start.Add(time.Duration(i) * time.Minute), Why: protocol.WhyHungUp}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := dad.helm()
	if len(h.Log) != logLines || !h.More || h.Log[0].Peer.Name != "149" {
		t.Fatalf("%d lines, more %v, first %+v", len(h.Log), h.More, h.Log[0])
	}
	old := dad.do("GET", fmt.Sprintf("/api/v1/log?before=%d", h.Log[len(h.Log)-1].At.UnixMilli()), nil, 200)
	list := old["log"].([]any)
	if len(list) != 50 || old["more"] != false || list[0].(map[string]any)["peer"].(map[string]any)["name"] != "49" {
		t.Errorf("%d older lines, more %v", len(list), old["more"])
	}
	dad.do("GET", "/api/v1/log?before=yesterday", nil, 400)
}

func TestDaysOffForEveryKid(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	juniper := dad.child("Juniper")
	dad.child("Otto")
	kid := dad.pair(juniper, "app").open(false)
	defer kid.close()
	kid.until(protocol.PhoneIs)
	day := func(n int) string {
		loc, _ := time.LoadLocation("America/New_York")
		return time.Now().In(loc).AddDate(0, 0, n).Format(time.DateOnly)
	}
	dad.do("POST", "/api/v1/off", answer{"from": day(3), "to": day(1)}, 400)
	dad.do("POST", "/api/v1/off", answer{"from": day(0), "to": day(6)}, 200)
	if b := kid.until(protocol.Bell); b.Why != "news" || !strings.HasPrefix(b.Say, "Dad gave you ") {
		t.Errorf("Juniper reads %+v", b)
	}
	h := dad.helm()
	for _, n := range []string{"Juniper", "Otto"} {
		if p := person(t, h, n); p.School || p.Tomorrow || len(p.Rules.Off) != 1 {
			t.Errorf("%s has %+v", n, p.Rules.Off)
		}
	}
	dad.do("POST", "/api/v1/off", answer{"from": day(2), "to": day(2), "people": []string{juniper}, "no": true}, 200)
	h = dad.helm()
	if a, b := person(t, h, "Juniper").Rules.Off, person(t, h, "Otto").Rules.Off; len(a) != 2 || len(b) != 1 {
		t.Errorf("Juniper has %+v, Otto %+v", a, b)
	}
	said(t, v.changes("Dad"), "Dad", "gave Juniper and Otto ")
	said(t, v.changes("Dad"), "Dad", "took ")
}
