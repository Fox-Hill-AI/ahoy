package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

func open(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fill(tx *Tx) error {
	return errors.Join(
		tx.AddHome(Home{ID: "h", Name: "Harbor Street", TZ: "America/New_York", KeepLog: 30, KeepMessages: 30}),
		tx.AddPerson(Person{ID: "p", HomeID: "h", Name: "Juniper", Rules: rules.Default(), Look: map[string]string{"face": "unicorn"}}),
		tx.AddPerson(Person{ID: "q", HomeID: "h", Name: "Dad", Grown: true, Captain: true, Rules: rules.AlwaysOpen()}),
		tx.AddDevice(Device{ID: "d", PersonID: "p", Name: "Tablet", Kind: "app"}, "the key"),
		tx.AddContact(Contact{ID: "c", OwnerID: "p", PersonID: "q", In: true, Out: true, Always: true, Grown: true}),
		tx.AddMessage(Message{ID: "m", PersonID: "p", From: protocol.Peer{Name: "Dad"}, Mime: "audio/wav", Seconds: 2, Created: time.Now()}, []byte("sound")),
	)
}

func TestEverythingComesBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ahoy.db")
	db := open(t, path)
	must(t, db.Do(fill))
	must(t, db.Close())

	db = open(t, path) // the second start must not run the first migration again
	must(t, db.Do(func(tx *Tx) error {
		d, err := tx.DeviceByKey("the key")
		if err != nil || d.ID != "d" {
			t.Errorf("device %+v %v", d, err)
		}
		if _, err := tx.DeviceByKey("another key"); !errors.Is(err, ErrNotFound) {
			t.Errorf("got %v", err)
		}
		w, err := tx.World()
		if err != nil {
			return err
		}
		p := w.People["p"]
		if p.Look["face"] != "unicorn" || p.Rules.Check() != nil || len(w.Crew["p"]) != 1 || w.Loc(p).String() != "America/New_York" {
			t.Errorf("got %+v", p)
		}
		return nil
	}))
	if b, err := os.ReadFile(path); err != nil || strings.Contains(string(b), "the key") {
		t.Error("a phone's key is in the file")
	}
	if i, err := os.Stat(path); err != nil || i.Mode().Perm()&0o077 != 0 {
		t.Errorf("others on this computer can read the file: %v", i.Mode())
	}
}

func TestRemovingAPersonRemovesTheirThings(t *testing.T) {
	db := open(t, ":memory:")
	must(t, db.Do(fill))
	must(t, db.Do(func(tx *Tx) error { return tx.DeletePerson("p") }))
	must(t, db.Do(func(tx *Tx) error {
		_, a := tx.Device("d")
		_, b := tx.Contact("c")
		_, c := tx.Message("m")
		for _, err := range []error{a, b, c} {
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("something is left: %v", err)
			}
		}
		return nil
	}))
}

func TestUpgradeAnExistingCrewWithABackupNumber(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ahoy.db")
	old, err := sql.Open("sqlite", "file:"+path)
	must(t, err)
	_, err = old.Exec(strings.Join(migrations[:3], "\n") + `
		PRAGMA user_version=3;
		INSERT INTO homes(id,name,tz,created) VALUES('h','Home','UTC',1);
		INSERT INTO people(id,home_id,name,flag,grown,captain,rules,created) VALUES
			('kid','h','June','{}',0,0,'{}',1), ('dad','h','Dad','{}',1,1,'{}',2);
		INSERT INTO contacts(id,owner_id,person_id,number,grown,pos,created) VALUES
			('app','kid','dad','',1,0,1), ('tel','kid',NULL,'15055550142',1,1,2);`)
	must(t, errors.Join(err, old.Close()))
	db := open(t, path)
	must(t, db.Do(func(tx *Tx) error {
		crew, err := tx.Contacts("kid")
		if err != nil || len(crew) != 2 || crew[0].Fallback != "" || crew[0].FallbackIn || crew[1].Number != "15055550142" {
			t.Fatalf("migration changed the original crew: %+v %v", crew, err)
		}
		c := crew[0]
		c.Fallback = crew[1].Number
		if err := tx.SaveContact(c); err == nil {
			t.Error("a duplicate number was accepted")
		}
		must(t, tx.AddLine(Line{ID: "l", HomeID: "h"}))
		c.Fallback, c.FallbackIn, c.LineID = "15055550143", true, "l"
		return tx.SaveContact(c)
	}))
	copyPath := filepath.Join(t.TempDir(), "restored.db")
	must(t, db.Backup(t.Context(), copyPath))
	copyDB := open(t, copyPath)
	must(t, copyDB.Do(func(tx *Tx) error {
		crew, err := tx.Contacts("kid")
		if err != nil || len(crew) != 2 || crew[0].ID != "app" || crew[0].Fallback != "15055550143" ||
			crew[0].LineID != "l" || !crew[0].FallbackIn || crew[1].Fallback != "" || crew[1].FallbackIn {
			t.Fatalf("restoring a copy changed the keys or callback permission: %+v %v", crew, err)
		}
		return nil
	}))
	must(t, db.Close())
	db = open(t, path)
	must(t, db.Do(func(tx *Tx) error {
		c, err := tx.ContactByNumber("kid", "15055550143")
		if err != nil || c.ID != "app" || !c.FallbackIn || c.LineID != "l" {
			t.Fatalf("lost the saved number: %+v %v", c, err)
		}
		must(t, tx.DeleteLine("l"))
		w, err := tx.World()
		must(t, err)
		c, ok := w.Knows("kid", "dad")
		if !ok || c.LineID != "" || w.Peer(c).Number != "" || w.Peer(c).Via != "ahoy" {
			t.Fatalf("removing the line changed the app: %+v", c)
		}
		return nil
	}))
	must(t, db.Check())
}

func TestAFailedChangeLeavesNothing(t *testing.T) {
	db := open(t, ":memory:")
	must(t, db.Do(fill))
	bad := errors.New("no")
	if err := db.Do(func(tx *Tx) error { must(t, tx.DeletePerson("p")); return bad }); !errors.Is(err, bad) {
		t.Fatal(err)
	}
	must(t, db.Do(func(tx *Tx) error { _, err := tx.Person("p"); return err }))
}

// The clock counts milliseconds, and two things can happen in the same one. They still come back in the order they came in.
func TestTheSameMomentKeepsItsOrder(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "ahoy.db"))
	must(t, db.Do(fill))
	at := time.Now().Add(time.Second)
	must(t, db.Do(func(tx *Tx) error {
		for _, id := range []string{"z", "a", "y", "b"} { // as random as real ones
			must(t, tx.AddAsk(Ask{ID: id, PersonID: "p", Kind: "time", Created: at}))
			must(t, tx.AddMessage(Message{ID: id, PersonID: "p", Mime: "audio/wav", Created: at}, []byte("sound")))
		}
		asks, err := tx.Asks("p")
		must(t, err)
		wishes, err := tx.Wishes("time")
		must(t, err)
		messages, err := tx.Messages("p")
		must(t, err)
		var got [3]string
		for i := range asks {
			got[0], got[1] = got[0]+asks[i].ID, got[1]+wishes[i].ID
		}
		for _, m := range messages {
			got[2] += m.ID
		}
		if got != [3]string{"zayb", "zayb", "byazm"} { // the newest message comes first
			t.Errorf("got %q", got)
		}
		return nil
	}))
}

func TestDialDetailsKeepOldCallRecordsReadable(t *testing.T) {
	db := open(t, ":memory:")
	must(t, db.Do(fill))
	c := Call{ID: "a", FromID: "p", To: protocol.Peer{Name: "Dad", Via: "number", Contact: "c"}, Started: time.Now(), Why: protocol.WhyNoLine}
	must(t, db.Do(func(tx *Tx) error { return tx.AddCall(c) }))
	var raw string
	must(t, db.sql.QueryRow("SELECT to_peer FROM calls WHERE id='a'").Scan(&raw))
	if raw != enc(c.To) {
		t.Fatalf("old record changed: %s", raw)
	}
	c.ID, c.Started = "b", c.Started.Add(time.Second)
	c.Dial = &protocol.DialAttempt{Backup: true, After: 15, Wait: 2, LineReply: protocol.LineReply{Code: 403}}
	must(t, db.Do(func(tx *Tx) error { return tx.AddCall(c) }))
	var oldReader protocol.Peer
	must(t, db.sql.QueryRow("SELECT to_peer FROM calls WHERE id='b'").Scan(js{&oldReader}))
	if oldReader != c.To {
		t.Fatalf("old reader got %+v", oldReader)
	}
	must(t, db.Do(func(tx *Tx) error {
		calls, err := tx.Calls("h", time.Time{}, 10)
		if err != nil {
			return err
		}
		if len(calls) != 2 || calls[0].To != c.To || calls[0].Dial == nil || *calls[0].Dial != *c.Dial || calls[1].To != c.To || calls[1].Dial != nil {
			t.Errorf("new reader got %+v", calls)
		}
		return nil
	}))
}

func TestTidy(t *testing.T) {
	db := open(t, ":memory:")
	must(t, db.Do(fill))
	today := time.Now().UTC().Format(time.DateOnly)
	old, fresh := time.Now().Add(-31*24*time.Hour), time.Now().Add(-29*24*time.Hour)
	must(t, db.Do(func(tx *Tx) error {
		tidy := func() error {
			more, err := tx.Tidy()
			if more {
				t.Error("there is more to do")
			}
			return err
		}
		return errors.Join(
			tx.AddCall(Call{ID: "old", FromID: "p", Started: old, Why: "hung-up"}),
			tx.AddCall(Call{ID: "fresh", FromID: "p", Started: fresh, Why: "hung-up"}),
			tx.AddMessage(Message{ID: "old", PersonID: "p", Mime: "audio/wav", Created: old}, []byte("x")),
			tx.AddInvite(Invite{ID: "i", HomeID: "h", Kind: "captain", Expires: time.Now().Add(-time.Minute)}, "token"),
			tx.AddFriendTime("p", time.Now().UTC().AddDate(0, 0, -9).Format(time.DateOnly), time.Minute),
			tx.AddFriendTime("p", today, time.Minute),
			tx.AddFriendTime("p", today, 90*time.Second),
			tidy(),
		)
	}))
	must(t, db.Do(func(tx *Tx) error {
		calls, err := tx.Calls("h", time.Time{}, 10)
		if err != nil || len(calls) != 1 || calls[0].ID != "fresh" {
			t.Errorf("calls %+v %v", calls, err)
		}
		msgs, err := tx.Messages("p")
		if err != nil || len(msgs) != 1 || msgs[0].ID != "m" {
			t.Errorf("messages %+v %v", msgs, err)
		}
		if spent, err := tx.FriendTime("p"); err != nil || len(spent) != 1 || spent[today] != 150*time.Second {
			t.Errorf("friend time %v %v", spent, err)
		}
		if _, err := tx.InviteByToken("token"); !errors.Is(err, ErrNotFound) {
			t.Errorf("an old invite still works: %v", err)
		}
		return nil
	}))
}

func TestBackup(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "ahoy.db"))
	must(t, db.Do(fill))
	path := filepath.Join(t.TempDir(), "copy.db")
	must(t, db.Backup(t.Context(), path))
	copied := open(t, path)
	must(t, copied.Do(func(tx *Tx) error { _, err := tx.DeviceByKey("the key"); return err }))
	if db.Backup(t.Context(), path) == nil {
		t.Error("a backup must not write over an older one")
	}
}

func TestANewerFileIsLeftAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ahoy.db")
	db := open(t, path)
	if _, err := db.sql.Exec("PRAGMA user_version = 9999"); err != nil {
		t.Fatal(err)
	}
	must(t, db.Close())
	if _, err := Open(path); err == nil {
		t.Error("an older Ahoy opened a newer file")
	}
}

// The file never gets smaller, so what somebody deletes has to count as room, or a full box would stay full for ever.
func TestDeletingMakesRoom(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "ahoy.db"))
	empty, big := db.Size(), []byte(strings.Repeat("sound", 1_000_000))
	must(t, db.Do(func(tx *Tx) error { return tx.Set("big", big) }))
	if full := db.Size(); full < empty+int64(len(big)) || db.unused.Load() > 1<<20 {
		t.Errorf("%d bytes when empty, %d when full, %d unused", empty, full, db.unused.Load())
	}
	must(t, db.Do(func(tx *Tx) error { return tx.Set("big", []byte("small")) }))
	if left := db.unused.Load(); left < int64(len(big)) || db.Size() > empty+1<<16 {
		t.Errorf("deleting makes room for %d bytes, and a copy has %d", left, db.Size())
	}
	must(t, db.Close())
	db = open(t, db.path)
	if db.unused.Load() < int64(len(big)) {
		t.Error("forgot about the room at the next start")
	}
}

// What was deleted leaves the disk too, also in a file from before Shrink.
func TestShrink(t *testing.T) {
	big := []byte(strings.Repeat("sound", 1_000_000))
	size := func(path string) int64 { i, err := os.Stat(path); must(t, err); return i.Size() }
	path := filepath.Join(t.TempDir(), "ahoy.db")
	old, err := sql.Open("sqlite", "file:"+path)
	must(t, err)
	_, err = old.Exec(migrations[0] + ";PRAGMA user_version = 1")
	must(t, errors.Join(err, old.Close()))
	for name, path := range map[string]string{"a new file": filepath.Join(t.TempDir(), "ahoy.db"), "an old file": path} {
		db := open(t, path)
		must(t, db.Do(func(tx *Tx) error { return tx.Set("big", big) }))
		must(t, db.Do(func(tx *Tx) error { return tx.Set("big", []byte("small")) }))
		must(t, db.Shrink(t.Context()))
		if n := size(path); n > 1<<20 || db.unused.Load() > 1<<16 {
			t.Errorf("%s has %d bytes, %d of them unused", name, n, db.unused.Load())
		}
		must(t, db.Check())
		must(t, db.Shrink(t.Context()))
	}
}

// TestManyMessages: what is deleted goes through the log first, and there may not be room for all of it at once.
func TestManyMessages(t *testing.T) {
	const many = 45
	sound := make([]byte, 1_000_000)
	for name, empty := range map[string]func(*Tx) (bool, error){
		"a person": func(tx *Tx) (bool, error) { return tx.EmptyPerson("p") },
		"a home":   func(tx *Tx) (bool, error) { return tx.EmptyHome("h") },
		"old ones": (*Tx).Tidy,
	} {
		path := filepath.Join(t.TempDir(), "ahoy.db")
		db := open(t, path)
		must(t, db.Do(fill))
		for i := range many {
			must(t, db.Do(func(tx *Tx) error {
				return tx.AddMessage(Message{ID: fmt.Sprint(i), PersonID: "p", Mime: "audio/wav", Created: time.Now().Add(-31 * 24 * time.Hour)}, sound)
			}))
		}
		must(t, db.Shrink(t.Context())) // begins with an empty log
		times := 0
		for more := true; more; times++ {
			must(t, db.Do(func(tx *Tx) (err error) { more, err = empty(tx); return err }))
			if i, err := os.Stat(path + "-wal"); err != nil || i.Size() > 25_000_000 {
				t.Errorf("%s: the log has %d bytes, %v", name, i.Size(), err)
			}
		}
		must(t, db.Do(func(tx *Tx) error {
			left, err := tx.Messages("p")
			if len(left) > 1 || times != 5 {
				t.Errorf("%s: %d messages are left after %d times", name, len(left), times)
			}
			return err
		}))
	}
}

// A file from before the second migration keeps its people, their minutes and its lines.
func TestUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ahoy.db")
	all := migrations
	migrations = all[:1]
	db, err := Open(path)
	migrations = all
	must(t, err)
	_, err = db.sql.Exec(`INSERT INTO homes(id, name, tz, created) VALUES('h', 'Harbor Street', 'UTC', 1);
		INSERT INTO people(id, home_id, name, flag, grown, captain, rules, created) VALUES('p', 'h', 'Juniper', '{}', 0, 0,
		'{"week":[{"start":0,"mode":"bed"}],"end":[{"start":0,"mode":"open"}],"schoolDays":[false,true,true,true,true,true,false],"dayOff":"2026-12-24","who":{"open":"crew","school":"grown","quiet":"none","bed":"none"},"dailyMinutes":45}', 1);
		INSERT INTO calls(id, from_id, from_peer, to_peer, from_counts, started) VALUES('c', 'p', '{}', '{}', 1, unixepoch() * 1000);
		INSERT INTO lines(id, home_id, name, server, transport, username, auth_user, password, caller_id, country, register, rings, address, emergency, created) VALUES('l', 'h', 'Home', 'sip.example.com', 'udp', 'u', '', 'p', '', '1', 1, '["p"]', '12 Harbor Street', 1, 1)`)
	must(t, err)
	must(t, db.Close())
	must(t, open(t, path).Do(func(tx *Tx) error {
		p, err := tx.Person("p")
		if err != nil || p.Rules.WeekMinutes != 45 || p.Rules.EndMinutes != 45 || p.Rules.Check() != nil {
			t.Errorf("%+v %v", p, err)
		}
		calls, err := tx.CallsOf("p", 5)
		if len(calls) != 1 {
			t.Errorf("calls %+v", calls)
		}
		if l, err := tx.Line("l"); err != nil || !l.Emergency || l.Number != "" || !l.Tested.IsZero() || l.Confirmed.IsZero() || len(l.Rings) != 1 {
			t.Errorf("line %+v %v", l, err)
		}
		return err
	}))
}
