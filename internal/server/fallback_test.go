package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

const cell = "15055550142"

type countedTrunk struct {
	fakeTrunk
	calls atomic.Int32
}

func (t *countedTrunk) Dial(l store.Line, number string, up func(protocol.Up)) func(protocol.Down) {
	t.calls.Add(1)
	return t.fakeTrunk.Dial(l, number, up)
}

func withBackup(t *testing.T, cfg Config) (*family, *countedTrunk, string) {
	line := &countedTrunk{}
	cfg.Trunk = line
	f := newFamily(t, cfg)
	f.do(func(tx *store.Tx) error {
		return errors.Join(tx.Set(store.OwnerKey, []byte("a")),
			tx.AddLine(store.Line{ID: "home", HomeID: "a", Name: "Home", Server: "sip.example.test", User: "home", Transport: "udp", Country: "1", Number: "15055550143", TestNumber: "15055550144", Rings: []string{"Juniper"}}),
			tx.AddLine(store.Line{ID: "other", HomeID: "a", Country: "1", Rings: []string{"Juniper"}}))
	})
	c, _ := f.s.mustWorld().Knows("Juniper", "Dad")
	path := "/api/v1/crew/" + c.ID
	f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": "(505) 555-0142", "line": "home"}}, 200)
	return f, line, path
}

func TestBackupGoesStraightToTheNumberWhenNoPhoneCanRing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, path := withBackup(t, Config{})
		f.steer(f.dad, "PATCH", path, answer{"max": 1}, 200)
		j := f.phone(f.juniper, "Juniper-1")
		view := f.s.phoneView(f.juniper, j.p.device)
		m := view.Crew[0]
		if len(view.Crew) != 3 || m.Name != "Dad" || m.Key != 1 || !m.Backup || m.Here || strings.Contains(toJSON(view), cell) {
			t.Fatalf("kid's crew: %+v", view.Crew)
		}
		// As sent by the keypad and by a single press of the Pi's button.
		j.up(protocol.Up{Type: protocol.Dial, Ref: "key", To: &protocol.Target{Digits: "1"}})
		call := j.last(protocol.Calling)
		if line.number != cell || line.line != "home" || call.Peer.Via != "number" || call.Peer.Contact != m.ID || call.Peer.Number != "" {
			t.Fatalf("got %q over %q, peer %+v", line.number, line.line, call.Peer)
		}
		f.phone(f.dad, "Dad-1").quiet() // waking up late must not restart app ringing
		line.up(protocol.Up{Type: protocol.Answer})
		join := j.last(protocol.Join)
		if join.Call != call.Call || join.Peer.Number != "" || join.Peer.Name != "Dad" {
			t.Fatalf("join %+v", join)
		}
		line.up(protocol.Up{Type: protocol.Media, State: "connected"})
		j.media("connected")
		if got := j.last(protocol.Live); got.Limit != 60 {
			t.Errorf("the line lost the call limit: %+v", got)
		}
		advance(61 * time.Second)
		if stop := j.last(protocol.Stop); stop.Why != protocol.WhyTimeUp || line.calls.Load() != 1 {
			t.Errorf("got %+v after %d calls", stop, line.calls.Load())
		}
		if log := f.log(); len(log) != 1 || log[0].ID != call.Call || log[0].ToID != "Dad" || log[0].To.Via != "number" || log[0].Seconds != 60 {
			t.Fatalf("the line and app must make one record: %+v", log)
		}
		if view := f.s.phoneView(f.juniper, j.p.device); len(view.Calls) != 1 || view.Calls[0].Peer.Contact != m.ID || view.Calls[0].Peer.Via != "number" || strings.Contains(toJSON(view), cell) {
			t.Errorf("kid's recent calls: %+v", view.Calls)
		}
	})
}

func TestBackupStopsEveryAppBeforeCallingOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, _ := withBackup(t, Config{})
		j := f.phone(f.juniper, "j")
		d, tablet := f.phone(f.dad, "d"), f.phone(f.dad, "t")
		j.dial(f.dad)
		start := j.last(protocol.Calling)
		d.last(protocol.Ring)
		tablet.last(protocol.Ring)
		d.media("ringing")
		j.last(protocol.Calling)
		advance(appFirst - time.Millisecond)
		if line.calls.Load() != 0 {
			t.Fatal("line rang alongside the app")
		}
		advance(2 * time.Millisecond)
		d.last(protocol.Stop)
		tablet.last(protocol.Stop)
		if later := j.last(protocol.Calling); later.Call != start.Call || later.Peer.Via != "number" || later.State != "trying" || line.calls.Load() != 1 {
			t.Fatalf("got %+v after %d calls", later, line.calls.Load())
		}
		d.say(protocol.Answer)
		d.last(protocol.Stop)
		tablet.say(protocol.HangUp)
		f.phone(f.dad, "late").quiet()
		line.up(protocol.Up{Type: protocol.Media, State: "ringing"})
		if r := j.last(protocol.Calling); r.State != "ringing" {
			t.Fatal("no progress from the line")
		}
		advance(ringFor - appFirst)
		if r := j.last(protocol.Stop); r.Why != protocol.WhyNoAnswer || line.calls.Load() != 1 || len(line.got) != 1 || line.got[0].Type != protocol.Stop {
			t.Fatalf("lost the overall timeout: %+v, line %+v", r, line.got)
		}
	})
}

func TestBackupReportsWhatTheLineActuallyDid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, _ := withBackup(t, Config{})
		j, d := f.phone(f.juniper, "j"), f.phone(f.dad, "d")
		j.dial(f.dad)
		d.last(protocol.Ring)
		d.media("ringing")
		j.last(protocol.Calling)
		advance(appFirst)
		d.last(protocol.Stop)
		call := j.last(protocol.Calling)
		if call.State != "trying" || call.Peer.Via != "number" {
			t.Fatalf("didn't switch to the line: %+v", call)
		}
		line.up(protocol.Up{Type: protocol.Media, State: "ringing", LineReply: protocol.LineReply{Code: 183}})
		j.quiet() // session progress, possibly a recorded announcement
		if live := f.helm(f.dad).Live; len(live) == 0 || live[0].State != "trying" {
			t.Fatalf("claimed a ringing phone: %+v", live)
		}
		advance(3 * time.Second)
		line.up(protocol.Up{Type: protocol.HangUp, State: protocol.WhyNoLine, LineReply: protocol.LineReply{Code: 403}})
		if stop := j.last(protocol.Stop); stop.Why != protocol.WhyNoLine || strings.Contains(toJSON(stop), `"code":403`) || strings.Contains(stop.Say, "403") {
			t.Fatalf("an adult's line detail reached the kid: %+v", stop)
		}
		log := f.log()
		want := protocol.DialAttempt{Backup: true, After: 15, Wait: 3, Progress: 183, LineReply: protocol.LineReply{Code: 403}}
		if len(log) != 1 || log[0].Dial == nil || *log[0].Dial != want || log[0].ID != call.Call || line.calls.Load() != 1 {
			t.Fatalf("wanted one failed attempt, got %+v", log)
		}
		helm := f.helm(f.dad)
		if len(helm.Log) != 2 || !helm.Log[0].Out || helm.Log[0].Dial == nil || *helm.Log[0].Dial != want || helm.Log[1].Dial != nil || strings.Contains(toJSON(helm.Log), cell) {
			t.Fatalf("wrong captain report: %+v", helm.Log)
		}
		for _, who := range []store.Person{f.juniper, f.dad} {
			history := toJSON(f.s.callsFor(who))
			if strings.Contains(history, `"dial"`) || strings.Contains(history, cell) {
				t.Fatal("phone history leaked line details")
			}
		}
	})
}

func TestBackupTracksRingingAndAnEarlyHangup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, _ := withBackup(t, Config{})
		j := f.phone(f.juniper, "j")
		j.dial(f.dad)
		j.last(protocol.Calling)
		for _, code := range []int{183, 180, 183} {
			line.up(protocol.Up{Type: protocol.Media, State: "ringing", LineReply: protocol.LineReply{Code: code}})
			if code == 180 {
				if got := j.last(protocol.Calling); got.State != "ringing" {
					t.Fatalf("no ringing: %+v", got)
				}
			} else {
				j.quiet()
			}
		}
		advance(6 * time.Second)
		j.say(protocol.HangUp)
		log := f.log()
		if len(log) != 1 || log[0].Dial == nil || !log[0].Dial.Backup || log[0].Dial.After != 0 || log[0].Dial.Progress != 180 || log[0].Dial.Wait != 6 || log[0].Why != protocol.WhyHungUp {
			t.Fatalf("bad report for caller hangup: %+v", log)
		}
	})
}

func TestBrowserCannotSupplyLineResults(t *testing.T) {
	var m protocol.Up
	if err := json.Unmarshal([]byte(`{"type":"hang-up","LineReply":{"code":403,"problem":"fabricated"}}`), &m); err != nil || m.LineReply != (protocol.LineReply{}) {
		t.Fatalf("browser supplied a line status: %+v, %v", m, err)
	}
}

func TestBackupStopsWhenTheCallOrPermissionChanges(t *testing.T) {
	for name, change := range map[string]func(*family, *countedTrunk, string, *tester, *tester){
		"answer":                func(f *family, l *countedTrunk, path string, j, d *tester) { d.say(protocol.Answer) },
		"decline":               func(f *family, l *countedTrunk, path string, j, d *tester) { d.say(protocol.HangUp) },
		"busy":                  func(f *family, l *countedTrunk, path string, j, d *tester) { d.media("busy") },
		"caller hung up":        func(f *family, l *countedTrunk, path string, j, d *tester) { j.say(protocol.HangUp) },
		"caller vanished":       func(f *family, l *countedTrunk, path string, j, d *tester) { f.s.detach(j.p) },
		"caller's string broke": func(f *family, l *countedTrunk, path string, j, d *tester) { j.media("away") },
		"line down": func(f *family, l *countedTrunk, path string, j, d *tester) {
			f.s.mu.Lock()
			l.down = map[string]bool{"home": true}
			f.s.mu.Unlock()
		},
		"line removed": func(f *family, l *countedTrunk, path string, j, d *tester) {
			f.steer(f.dad, "DELETE", "/api/v1/lines/home", nil, 200)
		},
		"number changed": func(f *family, l *countedTrunk, path string, j, d *tester) {
			f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": "5055550145", "line": "home"}}, 200)
		},
		"app only": func(f *family, l *countedTrunk, path string, j, d *tester) {
			f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"remove": true}}, 200)
		},
		"removed and added again": func(f *family, l *countedTrunk, path string, j, d *tester) {
			f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"remove": true}}, 200)
			f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": cell, "line": "home"}}, 200)
		},
		"paused": func(f *family, l *countedTrunk, path string, j, d *tester) {
			f.steer(f.dad, "PATCH", path, answer{"out": false}, 200)
		},
		"removed": func(f *family, l *countedTrunk, path string, j, d *tester) { f.steer(f.dad, "DELETE", path, nil, 200) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, line, path := withBackup(t, Config{})
				j, d := f.phone(f.juniper, "j"), f.phone(f.dad, "d")
				j.dial(f.dad)
				d.last(protocol.Ring)
				advance(appFirst - time.Second)
				change(f, line, path, j, d)
				advance(ringFor + connectIn)
				if line.calls.Load() != 0 {
					t.Fatalf("dialed %q after %s", line.number, name)
				}
				switch name {
				case "decline", "caller hung up", "line down":
					log := f.log()
					if len(log) != 1 || log[0].To.Via != "ahoy" || log[0].Dial == nil || !log[0].Dial.Skipped || !log[0].Dial.Backup {
						t.Fatalf("no record of the skipped backup: %+v", log)
					}
					if name != "line down" && log[0].Dial.After != 14 {
						t.Fatalf("wrong time in Ahoy: %+v", log[0].Dial)
					}
				}
			})
		})
	}
}

// The operator of a homemade phone stays connected when the phone itself has gone.
func TestBackupStopsRingingForACallerWhoIsAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, _ := withBackup(t, Config{})
		j, d := f.phone(f.juniper, "j"), f.phone(f.dad, "d")
		j.dial(f.dad)
		d.last(protocol.Ring)
		d.media("away") // only the caller's counts
		advance(appFirst + time.Second)
		if line.calls.Load() != 1 {
			t.Fatal("no call to the backup number")
		}
		j.last(protocol.Calling)
		j.media("away")
		if stop := j.last(protocol.Stop); stop.Why != protocol.WhyLost || len(line.got) != 1 || line.got[0].Type != protocol.Stop {
			t.Fatalf("the backup number still rings: %+v, line %+v", stop, line.got)
		}

		// A call that somebody has answered goes on.
		j.dial(f.dad)
		advance(appFirst + time.Second)
		line.up(protocol.Up{Type: protocol.Answer})
		j.last(protocol.Join)
		j.media("away")
		line.up(protocol.Up{Type: protocol.Media, State: "connected"})
		j.media("connected")
		j.last(protocol.Live)
	})
}

func TestBackupWaitsForAClosedApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sent := pushes{make(chan string, 8)}
		f, line, _ := withBackup(t, Config{Push: sent})
		f.do(func(tx *store.Tx) error {
			d, err := tx.Device("Dad-1")
			if err != nil {
				return err
			}
			d.Push = "dad"
			return tx.SaveDevice(d)
		})
		j := f.phone(f.juniper, "j")
		j.dial(f.dad)
		advance(5 * time.Second)
		if line.calls.Load() != 0 || len(sent.got) != 1 || <-sent.got != "dad: ring: Juniper is calling" {
			t.Fatal("didn't give the sleeping app a chance")
		}
		d := f.phone(f.dad, "Dad-1")
		d.last(protocol.Ring)
		d.say(protocol.Answer)
		advance(appFirst)
		if line.calls.Load() != 0 {
			t.Fatal("phone line rang after an answer")
		}
		j.say(protocol.HangUp)
		f.s.detach(d.p)
		j.dial(f.dad)
		advance(appFirst + time.Second)
		if line.calls.Load() != 1 || len(sent.got) != 2 || <-sent.got != "dad: ring: Juniper is calling" || <-sent.got != "dad: stop: Trying your phone number for Juniper" {
			t.Fatal("closed app wasn't told that ringing moved to the line")
		}
	})
}

func TestBackupAfterLosingWiFi(t *testing.T) {
	for _, reconnect := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			sent := pushes{make(chan string, 8)}
			f, line, _ := withBackup(t, Config{Push: sent})
			f.do(func(tx *store.Tx) error {
				d, err := tx.Device("Dad-1")
				if err != nil {
					return err
				}
				d.Push = "dad"
				return tx.SaveDevice(d)
			})
			j, d := f.phone(f.juniper, "j"), f.phone(f.dad, "Dad-1")
			j.dial(f.dad)
			d.last(protocol.Ring)
			advance(8 * time.Second)
			f.s.detach(d.p)
			advance(6 * time.Second)
			if line.calls.Load() != 0 || len(sent.got) != 1 || <-sent.got != "dad: ring: Juniper is calling" {
				t.Fatal("the app lost its chance to answer when WiFi dropped")
			}
			if reconnect {
				d = f.phone(f.dad, "Dad-1")
				d.last(protocol.Ring)
				d.say(protocol.Answer)
				j.last(protocol.Join)
			}
			advance(2 * time.Second)
			if reconnect && line.calls.Load() != 0 || !reconnect && line.calls.Load() != 1 {
				t.Fatalf("reconnected %v, got %d calls to the line", reconnect, line.calls.Load())
			}
		})
	}
}

func TestBackupDoesNotCallTheSameNumberTwiceAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, _ := withBackup(t, Config{})
		sibling := f.juniper
		sibling.ID, sibling.Name = "June", "June"
		f.do(func(tx *store.Tx) error {
			if err := tx.AddPerson(sibling); err != nil {
				return err
			}
			return befriend(tx, sibling, f.dad, true)
		})
		c, _ := f.s.mustWorld().Knows(sibling.ID, f.dad.ID)
		f.steer(f.dad, "PATCH", "/api/v1/crew/"+c.ID, answer{"fallback": answer{"number": cell, "line": "home"}}, 200)
		first, second := f.phone(f.juniper, "first"), f.phone(sibling, "second")
		first.dial(f.dad)
		first.last(protocol.Calling)
		second.dial(f.dad)
		if stop := second.last(protocol.Stop); stop.Why != protocol.WhyBusy || line.calls.Load() != 1 {
			t.Fatalf("second call %+v, dialed %d times", stop, line.calls.Load())
		}
		first.say(protocol.HangUp)
		second.dial(f.dad)
		if line.calls.Load() != 2 {
			t.Fatal("the number was still busy after hanging up")
		}
	})
}

func TestBackupDoesNotChangeHelpOrAuthorizeDigits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, path := withBackup(t, Config{})
		j := f.phone(f.juniper, "j")
		j.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Digits: cell}})
		j.last(protocol.Refused)
		j.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Help: true}})
		j.last(protocol.Stop)
		j.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Digits: "911"}})
		j.last(protocol.Refused)
		f.steer(f.dad, "PATCH", path, answer{"always": false}, 200)
		j.dial(f.dad) // midnight
		j.last(protocol.Refused)
		advance(ringFor)
		if line.calls.Load() != 0 {
			t.Fatal("a different call used Dad's backup")
		}
	})
}

func TestBackupIsPrivateAndNeedsAnApprovedLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _, path := withBackup(t, Config{Emergency: []string{"911", "15055550146"}})
		c := person(t, f.helm(f.dad), "Juniper").Crew[0]
		if c.Person != "Dad" || c.Number != "" || c.Fallback == nil || c.Fallback.Number != cell || c.Fallback.Incoming || c.Via != "ahoy" {
			t.Fatalf("wrong Helm entry: %+v", c)
		}
		if strings.Contains(toJSON(f.helm(f.mum)), cell) || strings.Contains(toJSON(f.changes("a")), cell) {
			t.Fatal("another family or the change log got a private number")
		}
		f.do(func(tx *store.Tx) error { return tx.AddLine(store.Line{ID: "foreign", HomeID: "b", Country: "1"}) })
		for _, number := range []string{"", "911", "933", "01911", "112", "999", "15055550143", "15055550144", "15055550146", "555 0142", "1#5055550142", "+123", "+0000000112", "+150555501427", "15055550142 ext. 3"} {
			f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": number, "line": "home"}}, 400)
		}
		for _, line := range []string{"", "foreign", "missing"} {
			f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": cell, "line": line}}, 400)
		}
		body := answer{"fallback": answer{"number": "+44 20 7946 0018", "line": "home"}}
		f.steer(f.juniper, "PATCH", path, body, 403)
		f.steer(f.mum, "PATCH", path, body, 404)
		for _, pair := range [][2]string{{"Dad", "Juniper"}, {"Juniper", "Milo"}} {
			other, _ := f.s.mustWorld().Knows(pair[0], pair[1])
			f.steer(f.dad, "PATCH", "/api/v1/crew/"+other.ID, body, 400)
		}
		f.steer(f.dad, "POST", "/api/v1/people/Juniper/crew", answer{"name": "Dad again", "number": "505-555-0142", "line": "home"}, 409)
		f.steer(f.dad, "PATCH", path, body, 200)
		if c := person(t, f.helm(f.dad), "Juniper").Crew[0]; c.Fallback.Number != "442079460018" {
			t.Error("lost the country code")
		}
		f.steer(f.dad, "PATCH", path, answer{"fallback": answer{}}, 400)
		f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"remove": true}}, 200)
		if c := person(t, f.helm(f.dad), "Juniper").Crew[0]; c.Fallback != nil || c.Person != "Dad" {
			t.Error("couldn't return to Ahoy only")
		}
	})
}

func TestBackupCanCombineAnExistingNumberOnlyByID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _, path := withBackup(t, Config{})
		f.steer(f.dad, "POST", "/api/v1/people/Juniper/crew", answer{"name": "Dad’s cell", "number": "5055550145", "line": "home"}, 200)
		crew := func() []protocol.Contact { return person(t, f.helm(f.dad), "Juniper").Crew }
		full := crew()
		dad, phone := full[0], full[3]
		f.do(func(tx *store.Tx) error {
			old := protocol.Peer{Contact: phone.ID, Name: phone.Name, Via: "number", Number: phone.Number}
			unknown := protocol.Peer{Via: "number", Number: phone.Number}
			return errors.Join(
				tx.AddCall(store.Call{ID: "placed", Started: time.Now(), FromID: f.juniper.ID, To: old, Seconds: 5}),
				tx.AddCall(store.Call{ID: "received", Started: time.Now(), ToID: f.juniper.ID, From: old, Seconds: 7}),
				tx.AddCall(store.Call{ID: "refused", Started: time.Now(), ToID: f.juniper.ID, From: unknown, Why: "not-in-crew"}))
		})
		f.steer(f.dad, "PATCH", "/api/v1/crew/"+phone.ID, answer{"number": cell}, 409)
		route := answer{"number": "15055550145", "line": "home"}
		for _, id := range []string{"", dad.ID, full[1].ID, "gone"} {
			route["replace"] = id
			f.steer(f.dad, "PATCH", path, answer{"fallback": route}, 409)
			if got := crew(); len(got) != 4 || got[0].Fallback.Number != cell || got[3].ID != phone.ID {
				t.Fatal("a conflict changed the crew")
			}
		}
		route["replace"] = phone.ID
		f.steer(f.dad, "PATCH", path, answer{"fallback": route}, 200)
		got := crew()
		if len(got) != 3 || got[0].ID != dad.ID || got[0].Fallback.Number != phone.Number || !got[0].Always {
			t.Fatalf("combined crew %+v", got)
		}
		recent := f.s.callsFor(f.juniper)
		if len(recent) != 2 || strings.Contains(toJSON(recent), phone.Number) {
			t.Fatalf("unexpected number history after combining entries: %+v", recent)
		}
		for _, call := range recent {
			if call.Peer.Contact != dad.ID || call.Peer.Name != "Dad" || call.Peer.Via != "number" {
				t.Fatalf("redial no longer uses Dad's flag: %+v", call)
			}
		}
	})
}

func TestBackupKeepsKeyNineWhenTheAppWasBelowTheNumber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _, path := withBackup(t, Config{})
		const list = "/api/v1/people/Juniper/crew"
		crew := func() []protocol.Contact { return person(t, f.helm(f.dad), "Juniper").Crew }
		for i := range 8 {
			f.steer(f.dad, "POST", list, answer{
				"name": fmt.Sprintf("Line %d", i), "number": fmt.Sprintf("505555015%d", i), "line": "home",
			}, 200)
		}
		full := crew()
		dad, phone := full[0], full[9]
		// Move the app to the end. The number is now on the last speed dial.
		var ids []string
		for _, c := range full[1:] {
			ids = append(ids, c.ID)
		}
		ids = append(ids, dad.ID)
		f.steer(f.dad, "PUT", list+"/order", ids, 200)
		f.steer(f.dad, "PATCH", path, answer{"fallback": answer{
			"number": phone.Number, "line": "home", "replace": phone.ID,
		}}, 200)
		got := crew()
		if len(got) != 10 || got[8].ID != dad.ID || !got[8].Always || got[8].Fallback == nil ||
			got[8].Fallback.Number != phone.Number || got[8].Fallback.Incoming {
			t.Fatalf("Dad lost his key or permissions changed: %+v", got)
		}
		for i, c := range got {
			if i != 8 && c.ID != ids[i] {
				t.Fatalf("combining entries moved contact %d", i+1)
			}
		}
	})
}

func TestBackupCallsInNeedTheirOwnYes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, path := withBackup(t, Config{})
		j := f.phone(f.juniper, "j")
		call := func(id string, want bool) {
			t.Helper()
			up, err := f.s.FromLine(id, cell, "A different name", func(protocol.Down) {})
			if !want {
				if !errors.Is(err, ErrRefused) {
					t.Fatal("an unapproved line rang")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			r := j.last(protocol.Ring)
			if r.Peer.Name != "Dad" || r.Peer.Number != "" || r.Peer.Via != "number" || "/api/v1/crew/"+r.Peer.Contact != path {
				t.Fatalf("unexpected caller %+v", r.Peer)
			}
			up(protocol.Up{Type: protocol.HangUp})
			j.last(protocol.Stop)
		}
		call("home", false)
		f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": cell, "line": "home", "incoming": true}}, 200)
		call("other", false)
		call("home", true)
		if got := f.s.callsFor(f.juniper); len(got) != 1 || got[0].Peer.Via != "number" || strings.Contains(toJSON(got), cell) {
			t.Fatalf("phone history %+v", got)
		}
		f.steer(f.dad, "PATCH", path, answer{"in": false}, 200)
		call("home", false)
		if line.calls.Load() != 0 {
			t.Fatal("an incoming call was forwarded back out")
		}
	})
}

func TestBackupChecksBothChildrenWhileAnIncomingCallRings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, first := withBackup(t, Config{})
		other := f.juniper
		other.ID, other.Name = "June", "June"
		f.do(func(tx *store.Tx) error {
			if err := tx.AddPerson(other); err != nil {
				return err
			}
			return befriend(tx, other, f.dad, true)
		})
		c, _ := f.s.mustWorld().Knows(other.ID, f.dad.ID)
		second := "/api/v1/crew/" + c.ID
		for _, path := range []string{first, second} {
			f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": cell, "line": "home", "incoming": true}}, 200)
		}
		f.steer(f.dad, "PATCH", "/api/v1/lines/home", answer{"rings": []string{f.juniper.ID, other.ID}}, 200)
		j, k := f.phone(f.juniper, "first"), f.phone(other, "second")
		if _, err := f.s.FromLine("home", cell, "", func(d protocol.Down) { line.got = append(line.got, d) }); err != nil {
			t.Fatal(err)
		}
		j.last(protocol.Ring)
		k.last(protocol.Ring)
		f.steer(f.dad, "PATCH", second, answer{"in": false}, 200)
		j.last(protocol.Stop)
		k.last(protocol.Bell) // June hears about the change after the call stops
		if len(line.got) != 1 || line.got[0].Type != protocol.Stop {
			t.Fatal("revoking the second child's permission left their call ringing")
		}
	})
}

func TestBackupCanBeRevokedWhileTheLineRings(t *testing.T) {
	for _, change := range []string{"remove", "replace", "disconnect", "delete line", "stop calls in", "stop reverse"} {
		t.Run(change, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, line, path := withBackup(t, Config{})
				j := f.phone(f.juniper, "j")
				incoming := change == "stop calls in" || change == "stop reverse"
				if incoming {
					f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": cell, "line": "home", "incoming": true}}, 200)
					if _, err := f.s.FromLine("home", cell, "", func(d protocol.Down) { line.got = append(line.got, d) }); err != nil {
						t.Fatal(err)
					}
					j.last(protocol.Ring)
				} else {
					j.dial(f.dad)
					if c := j.last(protocol.Calling); c.Peer.Via != "number" {
						t.Fatal("expected the phone line to be ringing")
					}
				}
				switch change {
				case "remove":
					f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"remove": true}}, 200)
				case "replace":
					f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": "5055550145", "line": "home"}}, 200)
				case "disconnect":
					f.s.detach(j.p)
				case "delete line":
					f.steer(f.dad, "DELETE", "/api/v1/lines/home", nil, 200)
					// Do not start using the other line, even on the next call.
					j.last(protocol.Stop)
					j.dial(f.dad)
					j.last(protocol.Stop)
					got := person(t, f.helm(f.dad), "Juniper").Crew[0].Fallback
					if got == nil || got.Ready || got.Line != "" {
						t.Fatalf("missing line is not flagged: %+v", got)
					}
				case "stop calls in":
					f.steer(f.dad, "PATCH", path, answer{"fallback": answer{"number": cell, "line": "home"}}, 200)
				case "stop reverse":
					back, _ := f.s.mustWorld().Knows("Dad", "Juniper")
					f.steer(f.dad, "PATCH", "/api/v1/crew/"+back.ID, answer{"out": false}, 200)
				}
				if len(line.got) != 1 || line.got[0].Type != protocol.Stop || line.calls.Load() > 1 {
					t.Fatalf("line got %+v after %d calls", line.got, line.calls.Load())
				}
				advance(ringFor)
				if len(f.s.calls) != 0 {
					t.Fatal("the call survived revocation")
				}
			})
		})
	}
}

func TestBackupDoesNotChangeLinesWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, line, _ := withBackup(t, Config{})
		j, d := f.phone(f.juniper, "j"), f.phone(f.dad, "d")
		j.dial(f.dad)
		d.last(protocol.Ring)
		f.do(func(tx *store.Tx) error {
			l, err := tx.Line("home")
			if err != nil {
				return err
			}
			l.User = "new account"
			return tx.SaveLine(l)
		})
		advance(appFirst + time.Second)
		d.say(protocol.Answer)
		if r := j.last(protocol.Join); r.Peer.Via != "ahoy" || line.calls.Load() != 0 {
			t.Fatal("a different account took over a call")
		}
	})
}
