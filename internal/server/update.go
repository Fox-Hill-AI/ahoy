package server

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/internal/update"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// A captain can bring a newer Ahoy to the box from the Helm. What may run there is decided elsewhere, by whoever starts
// Ahoy: see package update.

// Updater brings newer versions of Ahoy. It may be asked at any time, also while the server holds its lock, so it never
// calls the server back before it has answered.
type Updater interface {
	// Now is what the Helm shows.
	Now() protocol.Update
	// Look asks whether there is a newer version, in the background. Without hurry it only does so once in a while.
	Look(hurry bool)
	// Install brings a version here, in the background, and starts it when nobody is on the phone.
	Install(version string) error
	// Take is for a test build that a captain sends. size may be -1. It starts like any other.
	Take(in io.Reader, size int64) error
	// Back ends the trial of a new version.
	Back() error
	// Seen is for a captain who knows now that a version didn't run well.
	Seen() error
}

const (
	updateLimit = 150 << 20   // bytes of a file with a test build
	updateTime  = time.Hour   // for all of it
	updateStall = time.Minute // without anything
)

// Quiet says whether nobody would notice if this server ended now: nobody is on the phone, or was about to be, nobody who
// came to help is about to call back, and no captain is saving a copy.
func (s *Server) Quiet() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.calls) > 0 || s.copying || s.taking > 0 {
		return false
	}
	for _, t := range s.tickets {
		if time.Now().Before(t.until) { // somebody may be leaving a message
			return false
		}
	}
	for _, h := range s.helped {
		if time.Since(h.at) < callBack {
			return false
		}
	}
	return true
}

// Changed is for news about the box itself: every open Helm hears it.
func (s *Server) Changed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshSoon()
}

// Alert tells every captain of the home that owns this server something they must know now.
func (s *Server) Alert(say string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shout(s.world().Owner, say)
}

// updates is there for a captain of the home that owns the box, where it can update itself.
func (s *Server) updates(w http.ResponseWriter, me store.Person) Updater {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ownerOnly(w, me) {
		return nil
	}
	if s.cfg.Update == nil {
		s.oops(w, store.ErrNotFound)
		return nil
	}
	return s.cfg.Update
}

func (s *Server) lookForUpdate(w http.ResponseWriter, _ *http.Request, _ store.Device, me store.Person) {
	if u := s.updates(w, me); u != nil {
		u.Look(true)
		reply(w, map[string]bool{"ok": true})
	}
}

func (s *Server) installUpdate(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct{ Version string }
	if !read(w, r, &in) {
		return
	}
	if u := s.updates(w, me); u != nil {
		s.updated(w, me, u.Install(in.Version), "started the update to Ahoy "+clip(in.Version, 20))
	}
}

func (s *Server) sendUpdate(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	u := s.updates(w, me)
	if u == nil {
		return
	}
	if r.ContentLength > updateLimit {
		s.oops(w, explain(update.ErrNoAhoy))
		return
	}
	r.Body = &slowly{http.MaxBytesReader(w, r.Body, updateLimit), http.NewResponseController(w), time.Now().Add(updateTime)}
	s.updated(w, me, u.Take(r.Body, r.ContentLength), "sent a test build of Ahoy to the box")
}

func (s *Server) undoUpdate(w http.ResponseWriter, _ *http.Request, _ store.Device, me store.Person) {
	if u := s.updates(w, me); u != nil {
		err := u.Back()
		if errors.Is(err, update.ErrOutdated) {
			err = told{http.StatusConflict, "over", "The new version has run well for a while, so the one from before is gone."}
		}
		s.updated(w, me, err, "went back to the version of Ahoy from before")
	}
}

func (s *Server) sawUpdate(w http.ResponseWriter, _ *http.Request, _ store.Device, me store.Person) {
	if u := s.updates(w, me); u != nil {
		if err := u.Seen(); err != nil {
			s.oops(w, err)
			return
		}
		reply(w, map[string]bool{"ok": true})
	}
}

// updated answers, and writes down who did it.
func (s *Server) updated(w http.ResponseWriter, me store.Person, err error, did string) {
	if err != nil {
		s.log.Warn("no update", "error", err)
		s.oops(w, explain(err))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.save("write down an update", func(tx *store.Tx) error { return note(tx, me, "%s", did) })
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

// explain finds the words for a person.
func explain(err error) error {
	for _, e := range []struct {
		err error
		as  told
	}{
		{update.ErrOff, told{http.StatusForbidden, "off", "This box doesn’t take that kind of update."}},
		{update.ErrNotOurs, told{http.StatusBadGateway, "not-ours", ProblemWith(update.ErrNotOurs)}},
		{update.ErrNoSpace, told{http.StatusInsufficientStorage, "full", ProblemWith(update.ErrNoSpace)}},
		{update.ErrOutdated, told{http.StatusConflict, "outdated", "That version isn’t newer than the one on the box."}},
		{update.ErrTooSoon, told{http.StatusConflict, "too-soon", "The box is still trying out the last update. Try again in a few minutes."}},
		{update.ErrBusy, told{http.StatusConflict, "busy", "Another update is on its way already."}},
		{update.ErrNoAhoy, told{http.StatusBadRequest, "no-ahoy", "There is no Ahoy program in that file. Send ahoy-hat-card.zip, one of the .tar.gz files, or the program itself."}},
		{update.ErrOther, told{http.StatusBadRequest, "other", "That Ahoy is for another kind of computer, not for this box."}},
		{update.ErrDamaged, told{http.StatusBadRequest, "damaged", "The file didn’t arrive in one piece. Try again."}},
	} {
		if errors.Is(err, e.err) {
			return e.as
		}
	}
	return err
}

// ProblemWith says in plain words why an update couldn't be found or brought here.
func ProblemWith(err error) string {
	switch {
	case errors.Is(err, update.ErrNotOurs):
		return "What came isn’t signed by the makers of Ahoy, so the box didn’t take it."
	case errors.Is(err, update.ErrNoSpace):
		return "There isn’t enough room on the box’s memory card."
	case errors.Is(err, update.ErrDamaged):
		return "The update didn’t arrive in one piece. Try again."
	}
	return "The box couldn’t reach the place where new versions are. Try again later."
}

// slowly reads what a phone sends for as long as something comes.
type slowly struct {
	io.ReadCloser
	c   *http.ResponseController
	end time.Time
}

func (r *slowly) Read(b []byte) (int, error) {
	next := time.Now().Add(updateStall)
	if next.After(r.end) {
		next = r.end
	}
	_ = r.c.SetReadDeadline(next)
	return r.ReadCloser.Read(b)
}
