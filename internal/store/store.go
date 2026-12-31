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
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite" // the driver, in plain Go

	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

//go:embed schema.sql
var schema string

//go:embed 002.sql
var second string

//go:embed 003.sql
var third string

//go:embed 004.sql
var fourth string

// migrations brings an older file up to date. The number of the last one that
// ran is kept in the file's user_version. Never change one that was released.
// None may write the table messages anew: it can be most of a small box's
// memory card. A new column with a default value is fine, and so is a new table.
var migrations = []string{schema, second, third, fourth}

// ErrNotFound means there is no such thing, or that it is not yours to see.
var ErrNotFound = errors.New("not found")

// ErrNewer means that the file was made by a newer version of Ahoy.
var ErrNewer = errors.New("this file was made by a newer version of Ahoy")

// DB is the open file.
type DB struct {
	sql          *sql.DB
	path         string
	used, unused atomic.Int64 // bytes in the file, as of the last Do
}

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
	// Synchronous FULL: what a parent has just decided must still be there when somebody pulls the plug a second later.
	// Auto_vacuum INCREMENTAL lets Shrink work, and comes first, because it only counts for a file without anything in it.
	q := url.Values{"_pragma": {"auto_vacuum(2)", "foreign_keys(1)", "journal_mode(WAL)", "busy_timeout(5000)", "synchronous(FULL)", "secure_delete(1)", "journal_size_limit(20000000)"}, "_txlock": {"immediate"}}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	// One connection: a family's server is never busy, and nothing can deadlock.
	db.SetMaxOpenConns(1)
	d := &DB{sql: db, path: path}
	if err := d.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := d.measure(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	d.modern()
	return d, nil
}

func (d *DB) measure() error { return d.Do(func(*Tx) error { return nil }) }

// modern lets Shrink work for a file from before there was one, if there is room to write it anew once.
func (d *DB) modern() {
	mode := 0
	if err := d.sql.QueryRow("PRAGMA auto_vacuum").Scan(&mode); err != nil || mode == 2 {
		return
	}
	if free, ok := d.Disk(); ok && free > 3*d.Size() {
		_, _ = d.sql.Exec("VACUUM") // when it fails the file is as it was, only bigger than needed
	}
}

// Shrink gives the room that deleted things leave in the file back to the disk. It works in small steps, so that
// nobody has to wait for it.
func (d *DB) Shrink(ctx context.Context) error {
	for left := d.unused.Load(); left > 0; {
		if _, err := d.sql.ExecContext(ctx, "PRAGMA incremental_vacuum(500)"); err != nil {
			return err
		}
		if err := d.measure(); err != nil {
			return err
		}
		if now := d.unused.Load(); now < left {
			left = now
			continue
		}
		break // this file can't
	}
	_, err := d.sql.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

func (d *DB) migrate() error {
	var v int
	if err := d.sql.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v > len(migrations) {
		return ErrNewer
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

// Disk is how many bytes are free where the file is. ok is false when nobody can tell.
func (d *DB) Disk() (free int64, ok bool) {
	if d.path == ":memory:" {
		return 0, false
	}
	return room(filepath.Dir(d.path))
}

// Room is how much more fits into the file. What was deleted leaves room inside it until Shrink gives that back.
func (d *DB) Room() (free int64, ok bool) {
	free, ok = d.Disk()
	return free + d.unused.Load(), ok
}

// Size is how big a copy of the file would be.
func (d *DB) Size() int64 { return d.used.Load() }

// Check reads the whole file and says whether it is in order.
func (d *DB) Check() error {
	var say string
	if err := d.sql.QueryRow("PRAGMA quick_check(1)").Scan(&say); err != nil {
		return err
	}
	if say != "ok" {
		return errors.New(say)
	}
	return nil
}

// Backup writes a complete copy to a new file. Everybody else can go on working meanwhile.
func (d *DB) Backup(ctx context.Context, path string) error {
	// An empty file that only this user can read, before anything is written to it.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s is already there", path)
	} else if err != nil {
		return err
	}
	_ = f.Close()
	from := d.sql
	if d.path != ":memory:" { // a connection of its own only reads, and nobody has to wait for it
		if from, err = sql.Open("sqlite", "file:"+d.path+"?_pragma=busy_timeout(5000)"); err != nil {
			return err
		}
		defer from.Close()
	}
	if _, err := from.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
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
	var all, free, size int64
	if err := tx.QueryRow("SELECT * FROM pragma_page_count, pragma_freelist_count, pragma_page_size").Scan(&all, &free, &size); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	d.used.Store((all - free) * size)
	d.unused.Store(free * size)
	return nil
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

// orZero is for a column in which 0 stands for "never".
func orZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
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
	Code                  []byte // hash of the four digits that open the Helm, or nil
}

// Loc is the home's time zone.
func (h Home) Loc() *time.Location {
	if l, err := time.LoadLocation(h.TZ); err == nil {
		return l
	}
	return time.UTC
}

const homeCols = "id, name, tz, keep_log, keep_messages, code"

func scanHome(h *Home, scan func(...any) error) error {
	return scan(&h.ID, &h.Name, &h.TZ, &h.KeepLog, &h.KeepMessages, &h.Code)
}

// Homes lists every home on the server.
func (t *Tx) Homes() ([]Home, error) {
	return all(t, scanHome, "SELECT "+homeCols+" FROM homes ORDER BY created, rowid")
}

// Home finds one home.
func (t *Tx) Home(id string) (Home, error) {
	return one(t, scanHome, "SELECT "+homeCols+" FROM homes WHERE id = ?", id)
}

// AddHome stores a new home.
func (t *Tx) AddHome(h Home) error {
	return t.exec("INSERT INTO homes("+homeCols+", created) VALUES(?,?,?,?,?,?,?)", h.ID, h.Name, h.TZ, h.KeepLog, h.KeepMessages, h.Code, now())
}

// SaveHome stores a changed home.
func (t *Tx) SaveHome(h Home) error {
	return t.exec("UPDATE homes SET name=?, tz=?, keep_log=?, keep_messages=?, code=? WHERE id=?", h.Name, h.TZ, h.KeepLog, h.KeepMessages, h.Code, h.ID)
}

// DeleteHome removes a home and everything in it.
func (t *Tx) DeleteHome(id string) error { return t.exec("DELETE FROM homes WHERE id = ?", id) }

func now() int64 { return time.Now().UnixMilli() }

const day = 24 * 60 * 60 * 1000 // in milliseconds, like every time in here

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
	PrivateMessages         bool // captains cannot play them
	Since                   time.Time
}

const personCols = "id, home_id, name, flag, chose_flag, grown, captain, rules, look, also_ring, takes_messages, private_messages, created"

func scanPerson(p *Person, scan func(...any) error) error {
	return scan(&p.ID, &p.HomeID, &p.Name, js{&p.Flag}, &p.ChoseFlag, &p.Grown, &p.Captain, js{&p.Rules}, js{&p.Look}, &p.AlsoRing, &p.TakesMessages, &p.PrivateMessages, unix{&p.Since})
}

// Person finds one person.
func (t *Tx) Person(id string) (Person, error) {
	return one(t, scanPerson, "SELECT "+personCols+" FROM people WHERE id = ?", id)
}

// People lists a home, children first.
func (t *Tx) People(home string) ([]Person, error) {
	return all(t, scanPerson, "SELECT "+personCols+" FROM people WHERE home_id = ? ORDER BY grown, created, rowid", home)
}

// AddPerson stores a new person.
func (t *Tx) AddPerson(p Person) error {
	if p.Look == nil {
		p.Look = map[string]string{}
	}
	return t.exec("INSERT INTO people("+personCols+") VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", p.ID, p.HomeID, p.Name, enc(p.Flag), p.ChoseFlag, p.Grown, p.Captain, enc(p.Rules), enc(p.Look), p.AlsoRing, p.TakesMessages, p.PrivateMessages, now())
}

// SavePerson stores a changed person. A person never moves to another home.
func (t *Tx) SavePerson(p Person) error {
	return t.exec("UPDATE people SET name=?, flag=?, chose_flag=?, grown=?, captain=?, rules=?, look=?, also_ring=?, takes_messages=?, private_messages=? WHERE id=?", p.Name, enc(p.Flag), p.ChoseFlag, p.Grown, p.Captain, enc(p.Rules), enc(p.Look), p.AlsoRing, p.TakesMessages, p.PrivateMessages, p.ID)
}

// DeletePerson removes a person with their devices, crew and messages.
func (t *Tx) DeletePerson(id string) error { return t.exec("DELETE FROM people WHERE id = ?", id) }

/* ---------- devices ---------- */

// Device is one paired phone.
type Device struct {
	ID, PersonID, Name, Kind, App string
	Push                          string // a browser push subscription, as JSON
	LastSeen                      time.Time
	NoKeys                        bool // can't dial numbers
}

const deviceCols = "id, person_id, name, kind, app, push, last_seen, no_keys"

func scanDevice(d *Device, scan func(...any) error) error {
	return scan(&d.ID, &d.PersonID, &d.Name, &d.Kind, &d.App, &d.Push, unix{&d.LastSeen}, &d.NoKeys)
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
	return all(t, scanDevice, "SELECT "+deviceCols+" FROM devices WHERE person_id = ? ORDER BY created, rowid", person)
}

// AddDevice pairs a device with the key it will sign in with.
func (t *Tx) AddDevice(d Device, key string) error {
	return t.exec("INSERT INTO devices("+deviceCols+", key_hash, created) VALUES(?,?,?,?,?,?,?,?,?,?)", d.ID, d.PersonID, d.Name, d.Kind, d.App, d.Push, now(), d.NoKeys, Hash(key), now())
}

// SaveDevice stores a changed device.
func (t *Tx) SaveDevice(d Device) error {
	return t.exec("UPDATE devices SET name=?, app=?, push=?, last_seen=?, no_keys=? WHERE id=?", d.Name, d.App, d.Push, d.LastSeen.UnixMilli(), d.NoKeys, d.ID)
}

// DeleteDevice unpairs a device. Its key stops working at once.
func (t *Tx) DeleteDevice(id string) error { return t.exec("DELETE FROM devices WHERE id = ?", id) }

/* ---------- contacts ---------- */

// Contact is one person in somebody's crew.
type Contact struct {
	ID, OwnerID    string
	PersonID       string // somebody on this server, or
	Number         string // a number instead of an Ahoy person
	Fallback       string // a number to try after Ahoy, never shown on a kid's phone
	FallbackIn     bool   // also accept calls from this number
	LineID         string // the line for Number or Fallback
	Name           string // what this family calls them; empty for their own name
	Flag           protocol.Flag
	Grown, In, Out bool
	Always         bool
	Break          bool // the kid is taking a break from them
	Max, Pos       int
}

const contactCols = "id, owner_id, person_id, number, line_id, name, flag, grown, allow_in, allow_out, always, on_break, max_minutes, fallback, fallback_in, pos"

func scanContact(c *Contact, scan func(...any) error) error {
	return scan(&c.ID, &c.OwnerID, null{&c.PersonID}, &c.Number, null{&c.LineID}, &c.Name, js{&c.Flag}, &c.Grown, &c.In, &c.Out, &c.Always, &c.Break, &c.Max, &c.Fallback, &c.FallbackIn, &c.Pos)
}

// Contact finds one contact.
func (t *Tx) Contact(id string) (Contact, error) {
	return one(t, scanContact, "SELECT "+contactCols+" FROM contacts WHERE id = ?", id)
}

// Contacts lists a person's crew in order.
func (t *Tx) Contacts(owner string) ([]Contact, error) {
	return all(t, scanContact, "SELECT "+contactCols+" FROM contacts WHERE owner_id = ? ORDER BY pos, created, rowid", owner)
}

// ContactOf finds how owner knows another person on this server.
func (t *Tx) ContactOf(owner, person string) (Contact, error) {
	return one(t, scanContact, "SELECT "+contactCols+" FROM contacts WHERE owner_id = ? AND person_id = ?", owner, person)
}

// ContactByNumber finds the entry using a number, including outgoing-only backups.
func (t *Tx) ContactByNumber(owner, number string) (Contact, error) {
	return one(t, scanContact, "SELECT "+contactCols+" FROM contacts WHERE owner_id = ? AND (number <> '' OR fallback <> '') AND coalesce(nullif(number, ''), fallback) = ?", owner, number)
}

// AddContact puts somebody at the end of a crew.
func (t *Tx) AddContact(c Contact) error {
	flag := ""
	if c.Flag != (protocol.Flag{}) {
		flag = enc(c.Flag)
	}
	return t.exec(`INSERT INTO contacts(`+contactCols+`, created) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,
		(SELECT COALESCE(MAX(pos), -1) + 1 FROM contacts WHERE owner_id = ?), ?)`,
		c.ID, c.OwnerID, orNull(c.PersonID), c.Number, orNull(c.LineID), c.Name, flag, c.Grown, c.In, c.Out, c.Always, c.Break, c.Max, c.Fallback, c.FallbackIn, c.OwnerID, now())
}

// SaveContact stores a changed contact.
func (t *Tx) SaveContact(c Contact) error {
	flag := ""
	if c.Flag != (protocol.Flag{}) {
		flag = enc(c.Flag)
	}
	return t.exec("UPDATE contacts SET number=?, line_id=?, name=?, flag=?, grown=?, allow_in=?, allow_out=?, always=?, on_break=?, max_minutes=?, fallback=?, fallback_in=?, pos=? WHERE id=?", c.Number, orNull(c.LineID), c.Name, flag, c.Grown, c.In, c.Out, c.Always, c.Break, c.Max, c.Fallback, c.FallbackIn, c.Pos, c.ID)
}

// DeleteContact takes somebody out of a crew.
func (t *Tx) DeleteContact(id string) error { return t.exec("DELETE FROM contacts WHERE id = ?", id) }

/* ---------- invites ---------- */

// Invite is a link that works once.
type Invite struct {
	ID, HomeID, PersonID, Kind, Name string
	Grown, Always                    bool
	Expires                          time.Time
}

const inviteCols = "id, home_id, person_id, kind, name, grown, always, expires"

func scanInvite(i *Invite, scan func(...any) error) error {
	return scan(&i.ID, &i.HomeID, null{&i.PersonID}, &i.Kind, &i.Name, &i.Grown, &i.Always, unix{&i.Expires})
}

// InviteByToken finds an invite that can still be used.
func (t *Tx) InviteByToken(token string) (Invite, error) {
	return one(t, scanInvite, "SELECT "+inviteCols+" FROM invites WHERE token_hash = ? AND expires > ?", Hash(token), now())
}

// Invites lists a home's open invites.
func (t *Tx) Invites(home string) ([]Invite, error) {
	return all(t, scanInvite, "SELECT "+inviteCols+" FROM invites WHERE home_id = ? AND expires > ? ORDER BY created, rowid", home, now())
}

// AddInvite stores an invite and the token its link carries.
func (t *Tx) AddInvite(i Invite, token string) error {
	return t.exec("INSERT INTO invites("+inviteCols+", token_hash, created) VALUES(?,?,?,?,?,?,?,?,?,?)", i.ID, i.HomeID, orNull(i.PersonID), i.Kind, i.Name, i.Grown, i.Always, i.Expires.UnixMilli(), Hash(token), now())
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
	Number                                                                                   string    // what people call to reach it, if a captain has said so
	Tested                                                                                   time.Time // the last test call for 911 that got through
	Confirmed                                                                                time.Time // when a captain said that 911 gets the right address
	TestNumber                                                                               string    // the test line for 911 at this calling service, if it isn't 933
}

const lineCols = "id, home_id, name, server, transport, username, auth_user, password, caller_id, country, prefix, register, rings, address, emergency, number, tested, confirmed, test_number"

func scanLine(l *Line, scan func(...any) error) error {
	return scan(&l.ID, &l.HomeID, &l.Name, &l.Server, &l.Transport, &l.User, &l.AuthUser, &l.Password, &l.CallerID, &l.Country, &l.Prefix, &l.Register, js{&l.Rings}, &l.Address, &l.Emergency, &l.Number, unix{&l.Tested}, unix{&l.Confirmed}, &l.TestNumber)
}

// Line finds one line.
func (t *Tx) Line(id string) (Line, error) {
	return one(t, scanLine, "SELECT "+lineCols+" FROM lines WHERE id = ?", id)
}

// Lines lists a home's lines, or every line when home is empty.
func (t *Tx) Lines(home string) ([]Line, error) {
	return all(t, scanLine, "SELECT "+lineCols+" FROM lines WHERE home_id = ? OR ? = '' ORDER BY created, rowid", home, home)
}

// AddLine stores a new line.
func (t *Tx) AddLine(l Line) error {
	return t.exec("INSERT INTO lines("+lineCols+", created) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", l.ID, l.HomeID, l.Name, l.Server, l.Transport, l.User, l.AuthUser, l.Password, l.CallerID, l.Country, l.Prefix, l.Register, enc(l.Rings), l.Address, l.Emergency, l.Number, orZero(l.Tested), orZero(l.Confirmed), l.TestNumber, now())
}

// SaveLine stores a changed line.
func (t *Tx) SaveLine(l Line) error {
	return t.exec("UPDATE lines SET name=?, server=?, transport=?, username=?, auth_user=?, password=?, caller_id=?, country=?, prefix=?, register=?, rings=?, address=?, emergency=?, number=?, tested=?, confirmed=?, test_number=? WHERE id=?", l.Name, l.Server, l.Transport, l.User, l.AuthUser, l.Password, l.CallerID, l.Country, l.Prefix, l.Register, enc(l.Rings), l.Address, l.Emergency, l.Number, orZero(l.Tested), orZero(l.Confirmed), l.TestNumber, l.ID)
}

// LineTested notes that the test line of 911 was heard over this line.
func (t *Tx) LineTested(id string, at time.Time) error {
	return t.exec("UPDATE lines SET tested = ? WHERE id = ?", at.UnixMilli(), id)
}

// DeleteLine removes a line. Contacts on it stay, but cannot be reached.
func (t *Tx) DeleteLine(id string) error { return t.exec("DELETE FROM lines WHERE id = ?", id) }

/* ---------- calls ---------- */

// Call is one line of the call log.
type Call struct {
	ID, FromID, ToID string
	From, To         protocol.Peer // each as the other side knows them
	Started          time.Time
	Seconds          int
	Why              string
	Dial             *protocol.DialAttempt
}

// The destination snapshot is already JSON. Older versions read its peer
// fields and ignore the optional report. Never attach it to a phone's Peer.
type calledPeer struct {
	protocol.Peer
	Dial *protocol.DialAttempt `json:"dial,omitempty"`
}

const callCols = "id, from_id, to_id, from_peer, to_peer, started, seconds, why"

func scanCall(c *Call, scan func(...any) error) error {
	var to calledPeer
	err := scan(&c.ID, null{&c.FromID}, null{&c.ToID}, js{&c.From}, js{&to}, unix{&c.Started}, &c.Seconds, &c.Why)
	c.To, c.Dial = to.Peer, to.Dial
	return err
}

// AddCall writes a finished call into the log.
func (t *Tx) AddCall(c Call) error {
	return t.exec("INSERT INTO calls("+callCols+") VALUES(?,?,?,?,?,?,?,?)", c.ID, orNull(c.FromID), orNull(c.ToID), enc(c.From), enc(calledPeer{c.To, c.Dial}), c.Started.UnixMilli(), c.Seconds, c.Why)
}

// Calls lists the newest calls of everybody in a home, or the newest before a
// moment. A call with another family stays stored for as long as either family
// wants, and each sees only what it wants to keep itself.
func (t *Tx) Calls(home string, before time.Time, limit int) ([]Call, error) {
	if before.IsZero() {
		before = time.Now().AddDate(1, 0, 0)
	}
	return all(t, scanCall, "SELECT "+callCols+" FROM calls WHERE started < ?2 AND (from_id IN (SELECT id FROM people WHERE home_id = ?1) OR to_id IN (SELECT id FROM people WHERE home_id = ?1)) AND started > ?4 - ?5 * (SELECT keep_log FROM homes WHERE id = ?1) ORDER BY started DESC LIMIT ?3", home, before.UnixMilli(), limit, now(), day)
}

// CallsOf lists one person's newest calls.
func (t *Tx) CallsOf(person string, limit int) ([]Call, error) {
	return all(t, scanCall, "SELECT "+callCols+" FROM calls WHERE (from_id = ?1 OR to_id = ?1) AND started > ?3 - ?4 * (SELECT h.keep_log FROM people p JOIN homes h ON h.id = p.home_id WHERE p.id = ?1) ORDER BY started DESC LIMIT ?2", person, limit, now(), day)
}

// AddFriendTime counts time that a person spent with friends on a day, given as
// 2006-01-02.
func (t *Tx) AddFriendTime(person, day string, d time.Duration) error {
	return t.exec("INSERT INTO friend_time(person_id, day, seconds) VALUES(?,?,?) ON CONFLICT(person_id, day) DO UPDATE SET seconds = seconds + excluded.seconds", person, day, int64(d/time.Second))
}

// FriendTime is the time a person spent with friends on each of the last days.
func (t *Tx) FriendTime(person string) (map[string]time.Duration, error) {
	type row struct {
		day string
		s   int64
	}
	rows, err := all(t, func(r *row, scan func(...any) error) error { return scan(&r.day, &r.s) }, "SELECT day, seconds FROM friend_time WHERE person_id = ?", person)
	m := map[string]time.Duration{}
	for _, r := range rows {
		m[r.day] = time.Duration(r.s) * time.Second
	}
	return m, err
}

/* ---------- what changed ---------- */

// Change is something a captain did at the Helm.
type Change struct {
	Home, Who, Say string
	At             time.Time
}

// AddChange writes down what a captain did.
func (t *Tx) AddChange(c Change) error {
	return t.exec("INSERT INTO changes(home_id, who, say, at) VALUES(?,?,?,?)", c.Home, c.Who, c.Say, c.At.UnixMilli())
}

// Changes lists the newest changes in a home.
func (t *Tx) Changes(home string, limit int) ([]Change, error) {
	return all(t, func(c *Change, scan func(...any) error) error { return scan(&c.Home, &c.Who, &c.Say, unix{&c.At}) },
		"SELECT home_id, who, say, at FROM changes WHERE home_id = ? ORDER BY at DESC, id DESC LIMIT ?", home, limit)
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
	Listened     string // the captain who played it at the Helm
}

const messageCols = "id, person_id, from_peer, mime, seconds, wave, created, heard, listened"

func scanMessage(m *Message, scan func(...any) error) error {
	return scan(&m.ID, &m.PersonID, js{&m.From}, &m.Mime, &m.Seconds, &m.Wave, unix{&m.Created}, &m.Heard, &m.Listened)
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
	return all(t, scanMessage, "SELECT "+messageCols+" FROM messages WHERE person_id = ? ORDER BY created DESC, rowid DESC", person)
}

// AddMessage stores a recording.
func (t *Tx) AddMessage(m Message, sound []byte) error {
	return t.exec("INSERT INTO messages("+messageCols+", sound) VALUES(?,?,?,?,?,?,?,?,?,?)", m.ID, m.PersonID, enc(m.From), m.Mime, m.Seconds, m.Wave, m.Created.UnixMilli(), m.Heard, m.Listened, sound)
}

// HearMessage marks a message as listened to.
func (t *Tx) HearMessage(id string) error {
	return t.exec("UPDATE messages SET heard = 1 WHERE id = ?", id)
}

// ListenedTo writes down which captain played a message.
func (t *Tx) ListenedTo(id, who string) error {
	return t.exec("UPDATE messages SET listened = ? WHERE id = ?", who, id)
}

// DeleteMessage removes a recording for good.
func (t *Tx) DeleteMessage(id string) error { return t.exec("DELETE FROM messages WHERE id = ?", id) }

/* ---------- asking the captains ---------- */

// Ask is something that waits for a captain: a kid's wish, a call for help that
// nobody answered, or a friend whose family has said yes.
type Ask struct {
	ID, PersonID string
	Kind         string
	Name         string // whom it is about
	FriendID     string // the friend whose family said yes
	Note         string
	Created      time.Time
}

const askCols = "id, person_id, kind, name, friend_id, note, created"

func scanAsk(a *Ask, scan func(...any) error) error {
	return scan(&a.ID, &a.PersonID, &a.Kind, &a.Name, null{&a.FriendID}, &a.Note, unix{&a.Created})
}

// Asks lists what a person has asked for, oldest first.
func (t *Tx) Asks(person string) ([]Ask, error) {
	return all(t, scanAsk, "SELECT "+askCols+" FROM asks WHERE person_id = ? ORDER BY created, rowid", person)
}

// Wishes lists the open questions of one kind, from every home.
func (t *Tx) Wishes(kind string) ([]Ask, error) {
	return all(t, scanAsk, "SELECT "+askCols+" FROM asks WHERE kind = ? ORDER BY created, rowid", kind)
}

// Ask finds one question.
func (t *Tx) Ask(id string) (Ask, error) {
	return one(t, scanAsk, "SELECT "+askCols+" FROM asks WHERE id = ?", id)
}

// AddAsk stores a question.
func (t *Tx) AddAsk(a Ask) error {
	return t.exec("INSERT INTO asks("+askCols+") VALUES(?,?,?,?,?,?,?)", a.ID, a.PersonID, a.Kind, a.Name, orNull(a.FriendID), a.Note, a.Created.UnixMilli())
}

// DeleteAsk removes a question that was answered or taken back.
func (t *Tx) DeleteAsk(id string) error { return t.exec("DELETE FROM asks WHERE id = ?", id) }

/* ---------- keeping house ---------- */

// few is how many messages go in one transaction. What is deleted gets written over, and that goes through the log first.
// So many at once would need as much room on the disk again as they have had, and there may not be that much.
const few = 10

// dropMessages deletes a few messages, and says whether there may be more like them.
func (t *Tx) dropMessages(which string, args ...any) (more bool, err error) {
	res, err := t.tx.Exec(fmt.Sprintf("DELETE FROM messages WHERE id IN (SELECT id FROM messages WHERE %s LIMIT %d)", which, few), args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == few, err
}

// EmptyPerson and EmptyHome delete a few of the messages somebody has. Call them until there are no more, each time in a
// transaction of its own, before the person or the home goes.
func (t *Tx) EmptyPerson(id string) (more bool, err error) {
	return t.dropMessages("person_id = ?", id)
}

// EmptyHome is EmptyPerson for a whole home.
func (t *Tx) EmptyHome(id string) (more bool, err error) {
	return t.dropMessages("person_id IN (SELECT id FROM people WHERE home_id = ?)", id)
}

// Tidy deletes whatever a home no longer wants to keep, and stale invites. A
// call between two homes stays until the home that keeps it longest lets go.
// There may be more to do, like for EmptyPerson.
func (t *Tx) Tidy() (more bool, err error) {
	for _, q := range []string{
		"DELETE FROM invites WHERE expires <= ?1",
		"DELETE FROM asks WHERE created <= ?1 - 7 * 24 * 60 * 60 * 1000 OR (kind = 'time' AND created <= ?1 - 24 * 60 * 60 * 1000)",
		"DELETE FROM changes WHERE at <= ?1 - 90 * 24 * 60 * 60 * 1000",
		"DELETE FROM friend_time WHERE day < date(?1 / 1000, 'unixepoch', '-8 days')",
		`DELETE FROM calls WHERE started <= ?1 - ?2 * COALESCE((SELECT MAX(h.keep_log) FROM people p JOIN homes h ON h.id = p.home_id WHERE p.id IN (calls.from_id, calls.to_id)), 0)`,
	} {
		args := []any{now(), day}
		if !strings.Contains(q, "?2") {
			args = args[:1]
		}
		if err := t.exec(q, args...); err != nil && !errors.Is(err, ErrNotFound) {
			return false, err
		}
	}
	return t.dropMessages("created <= ?1 - ?2 * (SELECT h.keep_messages FROM people p JOIN homes h ON h.id = p.home_id WHERE p.id = messages.person_id)", now(), day)
}
