package server

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Fox-Hill-AI/ahoy/internal/chest"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
)

// A box can break, and the card in it wears out. So a captain can take away a copy of everything, locked with a
// password, and a new box can start from it. The page of the box itself doesn't give it out, because everybody at home
// can open that one.

const (
	copyKey      = "copied"    // the setting that says when somebody last saved a copy
	copyLasts    = time.Hour   // from making it to the download
	copyPassword = 10          // characters
	littleRoom   = 100_000_000 // bytes. With less than this, no new messages: what the family decides must still fit
)

// ready is a copy that waits for the phone that asked for it.
type ready struct {
	ticket, device, file string
	until                time.Time
}

// full is true when the disk has no room for more messages. Where people save copies, there is always room to make one.
func (s *Server) full() bool {
	free, ok := s.free()
	least := int64(littleRoom)
	if s.cfg.Copy != nil {
		least += 2 * s.db.Size()
	}
	return ok && free < least
}

func (s *Server) makeCopy(w http.ResponseWriter, r *http.Request, d store.Device, me store.Person) {
	var in struct{ Password string }
	if !read(w, r, &in) {
		return
	}
	s.mu.Lock()
	allowed, busy := s.ownerOnly(w, me), s.copying
	if allowed && !busy {
		s.copying = true
	}
	s.mu.Unlock()
	if !allowed {
		return
	}
	if busy {
		fail(w, http.StatusConflict, "busy", "Somebody is making a copy right now. Try again in a minute.")
		return
	}
	defer func() { s.mu.Lock(); s.copying = false; s.mu.Unlock() }()
	if s.cfg.Copy == nil {
		s.oops(w, store.ErrNotFound)
		return
	}
	if utf8.RuneCountInString(strings.TrimSpace(in.Password)) < copyPassword {
		fail(w, http.StatusBadRequest, "password", fmt.Sprintf("Choose at least %d characters. Three or four words are good.", copyPassword))
		return
	}
	s.mu.Lock()
	s.copy = ready{} // its file goes now
	s.mu.Unlock()
	file, err := s.cfg.Copy(r.Context(), in.Password)
	if err != nil {
		if errors.Is(err, chest.ErrFull) || s.full() {
			fail(w, http.StatusInsufficientStorage, "full", "There isn’t enough room on the box to make a copy. Delete some messages and try again.")
			return
		}
		s.oops(w, err)
		return
	}
	c := ready{ticket: store.NewSecret(), device: d.ID, file: file, until: time.Now().Add(copyLasts)}
	s.mu.Lock()
	s.copy = c
	s.mu.Unlock()
	time.AfterFunc(copyLasts, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.copy.ticket == c.ticket && !s.copying {
			s.copy = ready{}
			_ = os.Remove(c.file)
		}
	})
	reply(w, map[string]string{"path": "copy/" + c.ticket})
}

func (s *Server) takeCopy(w http.ResponseWriter, r *http.Request, d store.Device, me store.Person) {
	s.mu.Lock()
	c := s.copy
	s.mu.Unlock()
	if c.ticket == "" || c.ticket != r.PathValue("ticket") || c.device != d.ID || time.Now().After(c.until) {
		s.oops(w, store.ErrNotFound)
		return
	}
	f, err := os.Open(c.file)
	if err != nil {
		s.oops(w, err)
		return
	}
	defer f.Close() //nolint:errcheck // only read
	s.mu.Lock()
	s.taking++
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.taking--; s.mu.Unlock() }()
	i, err := f.Stat()
	if err != nil {
		s.oops(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Length", strconv.FormatInt(i.Size(), 10))
	h.Set("Content-Disposition", `attachment; filename="ahoy-copy-`+i.ModTime().In(s.zone(me)).Format(time.DateOnly)+`.ahoy"`)
	h.Set("Cache-Control", "no-store")
	if _, err := io.Copy(&patiently{w, http.NewResponseController(w)}, f); err != nil {
		s.log.Warn("a copy didn't reach the phone", "error", err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.save("remember the copy", func(tx *store.Tx) error {
		if err := tx.Set(copyKey, []byte(time.Now().UTC().Format(time.RFC3339))); err != nil {
			return err
		}
		return note(tx, me, "saved a copy of everything")
	}); err == nil {
		s.refreshSoon()
	}
}

// patiently writes for as long as the phone takes something. An update waits for the end.
type patiently struct {
	io.Writer
	c *http.ResponseController
}

func (w *patiently) Write(b []byte) (int, error) {
	_ = w.c.SetWriteDeadline(time.Now().Add(updateStall))
	return w.Writer.Write(b)
}

func (s *Server) zone(p store.Person) *time.Location {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.world().Loc(p)
}

// Copied says when somebody last saved a copy, or nil.
func Copied(tx *store.Tx) (*time.Time, error) { return moment(tx, copyKey) }

func moment(tx *store.Tx, key string) (*time.Time, error) {
	b, ok, err := tx.Setting(key)
	if err != nil || !ok {
		return nil, err
	}
	at, err := time.Parse(time.RFC3339, string(b))
	return &at, err
}

// lookedOver is for a captain who has seen what came back with an old copy: phones and people that were gone since.
func (s *Server) lookedOver(w http.ResponseWriter, _ *http.Request, _ store.Device, me store.Person) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ownerOnly(w, me) {
		return
	}
	if err := s.save("forget about the copy", func(tx *store.Tx) error { return tx.Unset(store.RestoredKey) }); err != nil {
		s.oops(w, err)
		return
	}
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}
