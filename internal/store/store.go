// Package store keeps the family's data in one SQLite file.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the driver, in plain Go

	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

//go:embed schema.sql
var schema string

// migrations brings an older file up to date. The number of the last one that
// ran is kept in the file's user_version. Never change one that was released.
var migrations = []string{schema}

// ErrNotFound means there is no such thing, or that it is not yours to see.
var ErrNotFound = errors.New("not found")

// DB is the open file.
type DB struct{ sql *sql.DB }

// Open opens the file at path and makes it if needed. Only the user who runs
// the server can read it.
func Open(path string) (*DB, error) {
	if path != ":memory:" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, err
		}
		_ = f.Close()
	}
	q := url.Values{"_pragma": {"foreign_keys(1)", "journal_mode(WAL)", "busy_timeout(5000)", "synchronous(NORMAL)", "secure_delete(1)"}, "_txlock": {"immediate"}}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	// One connection: a family's server is never busy, and nothing can deadlock.
	db.SetMaxOpenConns(1)
	d := &DB{db}
	if err := d.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return d, nil
}

func (d *DB) migrate() error {
	var v int
	if err := d.sql.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v > len(migrations) {
		return errors.New("this file was made by a newer version of Ahoy")
	}
	for ; v < len(migrations); v++ {
		if err := d.Do(func(tx *Tx) error {
			_, err := tx.tx.Exec(migrations[v] + fmt.Sprintf(";PRAGMA user_version = %d", v+1))
			return err
		}); err != nil {
			return fmt.Errorf("migration %d: %w", v+1, err)
		}
	}
	return nil
}

// Close closes the file.
func (d *DB) Close() error { return d.sql.Close() }

// Backup writes a complete copy to a new file.
func (d *DB) Backup(ctx context.Context, path string) error {
	// An empty file that only this user can read, before anything is written to it.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s is already there", path)
	} else if err != nil {
		return err
	}
	_ = f.Close()
	if _, err := d.sql.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

// Do runs f in one transaction. If f fails, nothing it did is kept.
func (d *DB) Do(f func(*Tx) error) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // does nothing after a commit
	if err := f(&Tx{tx}); err != nil {
		return err
	}
	return tx.Commit()
}

// Tx is one transaction.
type Tx struct{ tx *sql.Tx }

// NewID makes a short random id that is safe in a URL.
func NewID() string { return strings.ToLower(rand.Text()[:16]) }

// NewSecret makes a secret with 130 bits of chance in it.
func NewSecret() string { return strings.ToLower(rand.Text()) }

// Hash is how secrets are stored. They are long and random, so one round of
// SHA-256 is enough; there is nothing to guess.
func Hash(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

// one, all and exec keep the queries below short.
func one[T any](t *Tx, scan func(*T, func(...any) error) error, query string, args ...any) (T, error) {
	var v T
	err := scan(&v, t.tx.QueryRow(query, args...).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return v, err
}

func all[T any](t *Tx, scan func(*T, func(...any) error) error, query string, args ...any) ([]T, error) {
	rows, err := t.tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []T
	for rows.Next() {
		var v T
		if err := scan(&v, rows.Scan); err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func (t *Tx) exec(query string, args ...any) error {
	res, err := t.tx.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// js reads and writes a column that holds JSON.
type js struct{ v any }

func (j js) Scan(src any) error {
	s, ok := src.(string)
	if !ok || s == "" {
		return nil
	}
	return json.Unmarshal([]byte(s), j.v)
}

func enc(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only our own plain types come here
	}
	return string(b)
}

type unix struct{ t *time.Time }

func (u unix) Scan(src any) error {
	if n, ok := src.(int64); ok && n != 0 {
		*u.t = time.UnixMilli(n)
	}
	return nil
}

type null struct{ s *string }

func (n null) Scan(src any) error { *n.s, _ = src.(string); return nil }

func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

/* ---------- settings ---------- */

// Setting reads a value the server keeps for itself. ok is false if it is not set.
func (t *Tx) Setting(key string) (value []byte, ok bool, err error) {
	err = t.tx.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return value, err == nil, err
}

// Set stores a setting.
func (t *Tx) Set(key string, value []byte) error {
	return t.exec("INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
}

// Unset forgets a setting.
func (t *Tx) Unset(key string) error {
	if err := t.exec("DELETE FROM settings WHERE key = ?", key); !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

/* ---------- homes ---------- */

// Home is one family.
type Home struct {
	ID, Name, TZ          string
	KeepLog, KeepMessages int
}

// Loc is the home's time zone.
func (h Home) Loc() *time.Location {
	if l, err := time.LoadLocation(h.TZ); err == nil {
		return l
	}
	return time.UTC
}

const homeCols = "id, name, tz, keep_log, keep_messages"

func scanHome(h *Home, scan func(...any) error) error {
	return scan(&h.ID, &h.Name, &h.TZ, &h.KeepLog, &h.KeepMessages)
}

// Homes lists every home on the server.
func (t *Tx) Homes() ([]Home, error) {
	return all(t, scanHome, "SELECT "+homeCols+" FROM homes ORDER BY created")
}

// Home finds one home.
func (t *Tx) Home(id string) (Home, error) {
	return one(t, scanHome, "SELECT "+homeCols+" FROM homes WHERE id = ?", id)
}

// AddHome stores a new home.
func (t *Tx) AddHome(h Home) error {
	return t.exec("INSERT INTO homes("+homeCols+", created) VALUES(?,?,?,?,?,?)", h.ID, h.Name, h.TZ, h.KeepLog, h.KeepMessages, now())
}

// SaveHome stores a changed home.
func (t *Tx) SaveHome(h Home) error {
	return t.exec("UPDATE homes SET name=?, tz=?, keep_log=?, keep_messages=? WHERE id=?", h.Name, h.TZ, h.KeepLog, h.KeepMessages, h.ID)
}

// DeleteHome removes a home and everything in it.
func (t *Tx) DeleteHome(id string) error { return t.exec("DELETE FROM homes WHERE id = ?", id) }

func now() int64 { return time.Now().UnixMilli() }

/* ---------- people ---------- */

// Person has a phone.
type Person struct {
	ID, HomeID, Name        string
	Flag                    protocol.Flag
	ChoseFlag               bool // picked it themselves
	Grown, Captain          bool
	Rules                   rules.Rules
	Look                    map[string]string
	AlsoRing, TakesMessages bool
}

const personCols = "id, home_id, name, flag, chose_flag, grown, captain, rules, look, also_ring, takes_messages"

func scanPerson(p *Person, scan func(...any) error) error {
	return scan(&p.ID, &p.HomeID, &p.Name, js{&p.Flag}, &p.ChoseFlag, &p.Grown, &p.Captain, js{&p.Rules}, js{&p.Look}, &p.AlsoRing, &p.TakesMessages)
}

// Person finds one person.
func (t *Tx) Person(id string) (Person, error) {
	return one(t, scanPerson, "SELECT "+personCols+" FROM people WHERE id = ?", id)
}

// People lists a home, children first.
func (t *Tx) People(home string) ([]Person, error) {
	return all(t, scanPerson, "SELECT "+personCols+" FROM people WHERE home_id = ? ORDER BY grown, created, id", home)
}

// AddPerson stores a new person.
func (t *Tx) AddPerson(p Person) error {
	if p.Look == nil {
		p.Look = map[string]string{}
	}
	return t.exec("INSERT INTO people("+personCols+", created) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", p.ID, p.HomeID, p.Name, enc(p.Flag), p.ChoseFlag, p.Grown, p.Captain, enc(p.Rules), enc(p.Look), p.AlsoRing, p.TakesMessages, now())
}

// SavePerson stores a changed person. A person never moves to another home.
func (t *Tx) SavePerson(p Person) error {
	return t.exec("UPDATE people SET name=?, flag=?, chose_flag=?, grown=?, captain=?, rules=?, look=?, also_ring=?, takes_messages=? WHERE id=?", p.Name, enc(p.Flag), p.ChoseFlag, p.Grown, p.Captain, enc(p.Rules), enc(p.Look), p.AlsoRing, p.TakesMessages, p.ID)
}

// DeletePerson removes a person with their devices, crew and messages.
func (t *Tx) DeletePerson(id string) error { return t.exec("DELETE FROM people WHERE id = ?", id) }

/* ---------- devices ---------- */

// Device is one paired phone.
type Device struct {
	ID, PersonID, Name, Kind, App string
	Push                          string // a browser push subscription, as JSON
	LastSeen                      time.Time
}

const deviceCols = "id, person_id, name, kind, app, push, last_seen"

func scanDevice(d *Device, scan func(...any) error) error {
	return scan(&d.ID, &d.PersonID, &d.Name, &d.Kind, &d.App, &d.Push, unix{&d.LastSeen})
}

// DeviceByKey finds the device that holds this key.
func (t *Tx) DeviceByKey(key string) (Device, error) {
	return one(t, scanDevice, "SELECT "+deviceCols+" FROM devices WHERE key_hash = ?", Hash(key))
}

// Device finds one device.
func (t *Tx) Device(id string) (Device, error) {
	return one(t, scanDevice, "SELECT "+deviceCols+" FROM devices WHERE id = ?", id)
}

// Devices lists a person's devices.
func (t *Tx) Devices(person string) ([]Device, error) {
	return all(t, scanDevice, "SELECT "+deviceCols+" FROM devices WHERE person_id = ? ORDER BY created, id", person)
}

// AddDevice pairs a device with the key it will sign in with.
func (t *Tx) AddDevice(d Device, key string) error {
	return t.exec("INSERT INTO devices("+deviceCols+", key_hash, created) VALUES(?,?,?,?,?,?,?,?,?)", d.ID, d.PersonID, d.Name, d.Kind, d.App, d.Push, now(), Hash(key), now())
}

// SaveDevice stores a changed device.
func (t *Tx) SaveDevice(d Device) error {
	return t.exec("UPDATE devices SET name=?, app=?, push=?, last_seen=? WHERE id=?", d.Name, d.App, d.Push, d.LastSeen.UnixMilli(), d.ID)
}

// DeleteDevice unpairs a device. Its key stops working at once.
func (t *Tx) DeleteDevice(id string) error { return t.exec("DELETE FROM devices WHERE id = ?", id) }

/* ---------- contacts ---------- */

// Contact is one person in somebody's crew.
type Contact struct {
	ID, OwnerID    string
	PersonID       string // somebody on this server, or
	Number, LineID string // a number reached over a line
	Name           string // what this family calls them; empty for their own name
	Flag           protocol.Flag
	Grown, In, Out bool
	Always         bool
	Max, Pos       int
}

const contactCols = "id, owner_id, person_id, number, line_id, name, flag, grown, allow_in, allow_out, always, max_minutes, pos"

func scanContact(c *Contact, scan func(...any) error) error {
	return scan(&c.ID, &c.OwnerID, null{&c.PersonID}, &c.Number, null{&c.LineID}, &c.Name, js{&c.Flag}, &c.Grown, &c.In, &c.Out, &c.Always, &c.Max, &c.Pos)
}

// Contact finds one contact.
func (t *Tx) Contact(id string) (Contact, error) {
	return one(t, scanContact, "SELECT "+contactCols+" FROM contacts WHERE id = ?", id)
}

// Contacts lists a person's crew in order.
func (t *Tx) Contacts(owner string) ([]Contact, error) {
	return all(t, scanContact, "SELECT "+contactCols+" FROM contacts WHERE owner_id = ? ORDER BY pos, created, id", owner)
}

// ContactOf finds how owner knows another person on this server.
func (t *Tx) ContactOf(owner, person string) (Contact, error) {
	return one(t, scanContact, "SELECT "+contactCols+" FROM contacts WHERE owner_id = ? AND person_id = ?", owner, person)
}

// ContactByNumber finds how owner knows a number.
func (t *Tx) ContactByNumber(owner, number string) (Contact, error) {
	return one(t, scanContact, "SELECT "+contactCols+" FROM contacts WHERE owner_id = ? AND number = ?", owner, number)
}

// AddContact puts somebody at the end of a crew.
func (t *Tx) AddContact(c Contact) error {
	flag := ""
	if c.Flag != (protocol.Flag{}) {
		flag = enc(c.Flag)
	}
	return t.exec(`INSERT INTO contacts(`+contactCols+`, created) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,
		(SELECT COALESCE(MAX(pos), -1) + 1 FROM contacts WHERE owner_id = ?), ?)`,
		c.ID, c.OwnerID, orNull(c.PersonID), c.Number, orNull(c.LineID), c.Name, flag, c.Grown, c.In, c.Out, c.Always, c.Max, c.OwnerID, now())
}

// SaveContact stores a changed contact.
func (t *Tx) SaveContact(c Contact) error {
	flag := ""
	if c.Flag != (protocol.Flag{}) {
		flag = enc(c.Flag)
	}
	return t.exec("UPDATE contacts SET number=?, line_id=?, name=?, flag=?, grown=?, allow_in=?, allow_out=?, always=?, max_minutes=?, pos=? WHERE id=?", c.Number, orNull(c.LineID), c.Name, flag, c.Grown, c.In, c.Out, c.Always, c.Max, c.Pos, c.ID)
}

// DeleteContact takes somebody out of a crew.
func (t *Tx) DeleteContact(id string) error { return t.exec("DELETE FROM contacts WHERE id = ?", id) }

/* ---------- invites ---------- */

// Invite is a link that works once.
type Invite struct {
	ID, HomeID, PersonID, Kind, Name string
	Grown                            bool
	Expires                          time.Time
}

const inviteCols = "id, home_id, person_id, kind, name, grown, expires"

func scanInvite(i *Invite, scan func(...any) error) error {
	return scan(&i.ID, &i.HomeID, null{&i.PersonID}, &i.Kind, &i.Name, &i.Grown, unix{&i.Expires})
}

// InviteByToken finds an invite that can still be used.
func (t *Tx) InviteByToken(token string) (Invite, error) {
	return one(t, scanInvite, "SELECT "+inviteCols+" FROM invites WHERE token_hash = ? AND expires > ?", Hash(token), now())
}

// Invites lists a home's open invites.
func (t *Tx) Invites(home string) ([]Invite, error) {
	return all(t, scanInvite, "SELECT "+inviteCols+" FROM invites WHERE home_id = ? AND expires > ? ORDER BY created", home, now())
}

// AddInvite stores an invite and the token its link carries.
func (t *Tx) AddInvite(i Invite, token string) error {
	return t.exec("INSERT INTO invites("+inviteCols+", token_hash, created) VALUES(?,?,?,?,?,?,?,?,?)", i.ID, i.HomeID, orNull(i.PersonID), i.Kind, i.Name, i.Grown, i.Expires.UnixMilli(), Hash(token), now())
}

// DeleteInvite takes an invite back, or uses it up.
func (t *Tx) DeleteInvite(id string) error { return t.exec("DELETE FROM invites WHERE id = ?", id) }

/* ---------- lines ---------- */

// Line is a SIP connection to another platform.
type Line struct {
	ID, HomeID, Name, Server, Transport, User, AuthUser, Password, CallerID, Country, Prefix string
	Register                                                                                 bool
	Rings                                                                                    []string
	Address                                                                                  string
	Emergency                                                                                bool
}

const lineCols = "id, home_id, name, server, transport, username, auth_user, password, caller_id, country, prefix, register, rings, address, emergency"

func scanLine(l *Line, scan func(...any) error) error {
	return scan(&l.ID, &l.HomeID, &l.Name, &l.Server, &l.Transport, &l.User, &l.AuthUser, &l.Password, &l.CallerID, &l.Country, &l.Prefix, &l.Register, js{&l.Rings}, &l.Address, &l.Emergency)
}

// Line finds one line.
func (t *Tx) Line(id string) (Line, error) {
	return one(t, scanLine, "SELECT "+lineCols+" FROM lines WHERE id = ?", id)
}

// Lines lists a home's lines, or every line when home is empty.
func (t *Tx) Lines(home string) ([]Line, error) {
	return all(t, scanLine, "SELECT "+lineCols+" FROM lines WHERE home_id = ? OR ? = '' ORDER BY created, id", home, home)
}

// AddLine stores a new line.
func (t *Tx) AddLine(l Line) error {
	return t.exec("INSERT INTO lines("+lineCols+", created) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", l.ID, l.HomeID, l.Name, l.Server, l.Transport, l.User, l.AuthUser, l.Password, l.CallerID, l.Country, l.Prefix, l.Register, enc(l.Rings), l.Address, l.Emergency, now())
}

// SaveLine stores a changed line.
func (t *Tx) SaveLine(l Line) error {
	return t.exec("UPDATE lines SET name=?, server=?, transport=?, username=?, auth_user=?, password=?, caller_id=?, country=?, prefix=?, register=?, rings=?, address=?, emergency=? WHERE id=?", l.Name, l.Server, l.Transport, l.User, l.AuthUser, l.Password, l.CallerID, l.Country, l.Prefix, l.Register, enc(l.Rings), l.Address, l.Emergency, l.ID)
}

// DeleteLine removes a line. Contacts on it stay, but cannot be reached.
func (t *Tx) DeleteLine(id string) error { return t.exec("DELETE FROM lines WHERE id = ?", id) }

/* ---------- calls ---------- */

// Call is one line of the call log.
type Call struct {
	ID, FromID, ToID     string
	From, To             protocol.Peer // each as the other side knows them
	FromCounts, ToCounts bool          // uses up that person's friend minutes
	Started              time.Time
	Seconds              int
	Why                  string
}

const callCols = "id, from_id, to_id, from_peer, to_peer, from_counts, to_counts, started, seconds, why"

func scanCall(c *Call, scan func(...any) error) error {
	return scan(&c.ID, null{&c.FromID}, null{&c.ToID}, js{&c.From}, js{&c.To}, &c.FromCounts, &c.ToCounts, unix{&c.Started}, &c.Seconds, &c.Why)
}

// AddCall writes a finished call into the log.
func (t *Tx) AddCall(c Call) error {
	return t.exec("INSERT INTO calls("+callCols+") VALUES(?,?,?,?,?,?,?,?,?,?)", c.ID, orNull(c.FromID), orNull(c.ToID), enc(c.From), enc(c.To), c.FromCounts, c.ToCounts, c.Started.UnixMilli(), c.Seconds, c.Why)
}

// Calls lists the newest calls of everybody in a home.
func (t *Tx) Calls(home string, limit int) ([]Call, error) {
	return all(t, scanCall, "SELECT "+callCols+" FROM calls WHERE from_id IN (SELECT id FROM people WHERE home_id = ?1) OR to_id IN (SELECT id FROM people WHERE home_id = ?1) ORDER BY started DESC LIMIT ?2", home, limit)
}

// CallsOf lists one person's newest calls.
func (t *Tx) CallsOf(person string, limit int) ([]Call, error) {
	return all(t, scanCall, "SELECT "+callCols+" FROM calls WHERE from_id = ?1 OR to_id = ?1 ORDER BY started DESC LIMIT ?2", person, limit)
}

// FriendTime adds up the time a person spent with friends since a moment.
func (t *Tx) FriendTime(person string, since time.Time) (time.Duration, error) {
	var s int64
	err := t.tx.QueryRow("SELECT COALESCE(SUM(seconds), 0) FROM calls WHERE started >= ?2 AND ((from_id = ?1 AND from_counts) OR (to_id = ?1 AND to_counts))", person, since.UnixMilli()).Scan(&s)
	return time.Duration(s) * time.Second, err
}

/* ---------- messages ---------- */

// Message is a recording somebody left for a person.
type Message struct {
	ID, PersonID string
	From         protocol.Peer
	Mime         string
	Seconds      int
	Wave         string // how loud it is along the way, one digit for each piece
	Created      time.Time
	Heard        bool
}

const messageCols = "id, person_id, from_peer, mime, seconds, wave, created, heard"

func scanMessage(m *Message, scan func(...any) error) error {
	return scan(&m.ID, &m.PersonID, js{&m.From}, &m.Mime, &m.Seconds, &m.Wave, unix{&m.Created}, &m.Heard)
}

// Message finds one message, without its sound.
func (t *Tx) Message(id string) (Message, error) {
	return one(t, scanMessage, "SELECT "+messageCols+" FROM messages WHERE id = ?", id)
}

// MessageSound is the recording itself.
func (t *Tx) MessageSound(id string) (b []byte, err error) {
	err = t.tx.QueryRow("SELECT sound FROM messages WHERE id = ?", id).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return b, err
}

// Messages lists a person's messages, newest first.
func (t *Tx) Messages(person string) ([]Message, error) {
	return all(t, scanMessage, "SELECT "+messageCols+" FROM messages WHERE person_id = ? ORDER BY created DESC, id", person)
}

// AddMessage stores a recording.
func (t *Tx) AddMessage(m Message, sound []byte) error {
	return t.exec("INSERT INTO messages("+messageCols+", sound) VALUES(?,?,?,?,?,?,?,?,?)", m.ID, m.PersonID, enc(m.From), m.Mime, m.Seconds, m.Wave, m.Created.UnixMilli(), m.Heard, sound)
}

// HearMessage marks a message as listened to.
func (t *Tx) HearMessage(id string) error {
	return t.exec("UPDATE messages SET heard = 1 WHERE id = ?", id)
}

// DeleteMessage removes a recording for good.
func (t *Tx) DeleteMessage(id string) error { return t.exec("DELETE FROM messages WHERE id = ?", id) }

/* ---------- asking the captains ---------- */

// Ask is something a kid would like a captain to say yes to.
type Ask struct {
	ID, PersonID string
	Kind         string // "friend" or "time"
	Name         string // the friend's
	Created      time.Time
}

const askCols = "id, person_id, kind, name, created"

func scanAsk(a *Ask, scan func(...any) error) error {
	return scan(&a.ID, &a.PersonID, &a.Kind, &a.Name, unix{&a.Created})
}

// Asks lists what a person has asked for, oldest first.
func (t *Tx) Asks(person string) ([]Ask, error) {
	return all(t, scanAsk, "SELECT "+askCols+" FROM asks WHERE person_id = ? ORDER BY created, id", person)
}

// Ask finds one question.
func (t *Tx) Ask(id string) (Ask, error) {
	return one(t, scanAsk, "SELECT "+askCols+" FROM asks WHERE id = ?", id)
}

// AddAsk stores a question.
func (t *Tx) AddAsk(a Ask) error {
	return t.exec("INSERT INTO asks("+askCols+") VALUES(?,?,?,?,?)", a.ID, a.PersonID, a.Kind, a.Name, a.Created.UnixMilli())
}

// DeleteAsk removes a question that was answered or taken back.
func (t *Tx) DeleteAsk(id string) error { return t.exec("DELETE FROM asks WHERE id = ?", id) }

/* ---------- keeping house ---------- */

// Tidy deletes whatever a home no longer wants to keep, and stale invites. A
// call between two homes stays until the home that keeps it longest lets go.
func (t *Tx) Tidy() error {
	const day = 24 * 60 * 60 * 1000
	for _, q := range []string{
		"DELETE FROM invites WHERE expires <= ?1",
		"DELETE FROM asks WHERE created <= ?1 - 7 * 24 * 60 * 60 * 1000 OR (kind = 'time' AND created <= ?1 - 24 * 60 * 60 * 1000)",
		`DELETE FROM messages WHERE created <= ?1 - ?2 * (SELECT h.keep_messages FROM people p JOIN homes h ON h.id = p.home_id WHERE p.id = messages.person_id)`,
		`DELETE FROM calls WHERE started <= ?1 - ?2 * COALESCE((SELECT MAX(h.keep_log) FROM people p JOIN homes h ON h.id = p.home_id WHERE p.id IN (calls.from_id, calls.to_id)), 0)`,
	} {
		args := []any{now(), day}
		if !strings.Contains(q, "?2") {
			args = args[:1]
		}
		if err := t.exec(q, args...); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}
