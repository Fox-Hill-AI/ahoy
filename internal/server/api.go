package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

const (
	maxBody    = 64 << 10
	maxSound   = 2_100_000 // 65 seconds of 16-bit, 16 kHz sound
	maxCrew    = 60
	maxPeople  = 40 // in one home
	maxHomes   = 50 // on one server
	maxOpen    = 8  // connections of one phone at the same time
	maxUnheard = 50
)

type signedIn func(http.ResponseWriter, *http.Request, store.Device, store.Person)

func (s *Server) routes(mux *http.ServeMux) {
	open := func(pattern string, f http.HandlerFunc) { mux.HandleFunc(pattern, f) }
	phone := func(pattern string, f signedIn) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			d, p, err := s.who(r)
			switch {
			case errors.Is(err, errSignedOut):
				fail(w, http.StatusUnauthorized, "signed-out", "This phone isn’t part of an Ahoy home yet.")
			case err != nil:
				s.oops(w, err)
			case r.Method != http.MethodGet && !s.patient(w, p, 0.5): // 120 changes at once, then two a second
			default:
				f(w, r, d, p)
			}
		})
	}
	captain := func(pattern string, f signedIn) {
		phone(pattern, func(w http.ResponseWriter, r *http.Request, d store.Device, p store.Person) {
			if !p.Captain {
				fail(w, http.StatusForbidden, "captain", "Only a captain of this home can do that.")
				return
			}
			f(w, r, d, p)
		})
	}

	open("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	open("GET /api/v1/info", s.info)
	open("POST /api/v1/setup", s.setup)
	open("POST /api/v1/pair", s.pairStart)
	open("POST /api/v1/pair/{id}/wait", s.pairWait)
	open("POST /api/v1/invite/look", s.inviteLook)
	open("POST /api/v1/invite/use", s.inviteUse)

	phone("GET /api/v1/phone", s.socket)
	phone("POST /api/v1/me/renew", s.renew)
	phone("PUT /api/v1/me/look", s.setLook)
	phone("PUT /api/v1/me/flag", s.setFlag)
	phone("POST /api/v1/me/asks", s.ask)
	phone("DELETE /api/v1/me/asks/{id}", s.unask)
	phone("PUT /api/v1/me/push", s.setPush)
	phone("POST /api/v1/messages", s.leaveMessage)
	phone("GET /api/v1/messages/{id}/sound", s.playMessage)
	phone("POST /api/v1/messages/{id}/heard", s.hearMessage)
	phone("DELETE /api/v1/messages/{id}", s.deleteMessage)

	captain("PATCH /api/v1/home", s.editHome)
	captain("POST /api/v1/bell", s.bell)
	captain("POST /api/v1/people", s.addChild)
	captain("PATCH /api/v1/people/{id}", s.editPerson)
	captain("DELETE /api/v1/people/{id}", s.deletePerson)
	captain("PUT /api/v1/people/{id}/rules", s.setRules)
	captain("POST /api/v1/people/{id}/minutes", s.moreMinutes)
	captain("DELETE /api/v1/asks/{id}", s.sayNo)
	captain("POST /api/v1/people/{id}/hush", s.hush)
	captain("POST /api/v1/people/{id}/crew", s.addContact)
	captain("PUT /api/v1/people/{id}/crew/order", s.orderCrew)
	captain("PATCH /api/v1/crew/{id}", s.editContact)
	captain("DELETE /api/v1/crew/{id}", s.deleteContact)
	captain("PATCH /api/v1/devices/{id}", s.editDevice)
	phone("DELETE /api/v1/devices/{id}", s.deleteDevice)
	captain("POST /api/v1/pair/look", s.pairLook)
	captain("POST /api/v1/pair/decide", s.pairDecide)
	captain("POST /api/v1/invites", s.inviteNew)
	captain("DELETE /api/v1/invites/{id}", s.inviteDelete)
	captain("POST /api/v1/calls/{id}/end", s.endCall)
	captain("POST /api/v1/calls/{id}/more", s.moreTime)
	captain("DELETE /api/v1/homes/{id}", s.deleteHome)
	captain("POST /api/v1/lines", s.addLine)
	captain("PATCH /api/v1/lines/{id}", s.editLine)
	captain("DELETE /api/v1/lines/{id}", s.deleteLine)
}

/* ---------- small tools ---------- */

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// fail answers with a word for programs and a sentence for people.
func fail(w http.ResponseWriter, code int, why, say string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"why": why, "say": say})
}

func (s *Server) oops(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "not-found", "That isn’t there any more.")
		return
	}
	if t, ok := errors.AsType[told](err); ok {
		fail(w, t.code, t.why, t.say)
		return
	}
	s.log.Error("request failed", "error", err)
	fail(w, http.StatusInternalServerError, "error", "Something went wrong on the server. Please try again.")
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if t, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(t) != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "json", "Send JSON.")
		return false
	}
	hurry := http.NewResponseController(w) // nobody may hold a connection open by sending slowly
	_ = hurry.SetReadDeadline(time.Now().Add(15 * time.Second))
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v)
	_ = hurry.SetReadDeadline(time.Time{})
	if err != nil {
		fail(w, http.StatusBadRequest, "json", "That request could not be read.")
		return false
	}
	return true
}

// gentle slows down callers who are not signed in.
func (s *Server) gentle(w http.ResponseWriter, r *http.Request, cost float64) bool {
	if s.limits.spend(s.ip(r), cost) {
		return true
	}
	return slowDown(w)
}

// patient slows down one person who is signed in, wherever they are.
func (s *Server) patient(w http.ResponseWriter, me store.Person, cost float64) bool {
	return s.limits.spend(me.ID, cost) || slowDown(w)
}

func slowDown(w http.ResponseWriter) bool {
	w.Header().Set("Retry-After", "30")
	fail(w, http.StatusTooManyRequests, "slow-down", "Too many tries. Wait half a minute.")
	return false
}

// room says whether a home can take one more person. Hold s.mu.
func (s *Server) room(w http.ResponseWriter, home string) bool {
	n := 0
	for _, p := range s.world().People {
		if p.HomeID == home {
			n++
		}
	}
	if n >= maxPeople {
		fail(w, http.StatusConflict, "full", "This home is full.")
	}
	return n < maxPeople
}

func cleanName(v string) string {
	return clip(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) && r != '\u200c' && r != '\u200d' { // letters nobody sees; two joiners belong to some languages and to emoji
			return -1
		}
		return r
	}, v), 30)
}

var word = regexp.MustCompile(`^[a-z0-9-]{1,20}$`)

var flags = []protocol.Flag{{P: "bolt", A: "lagoon", B: "doubloon"}, {P: "octopus", A: "flare", B: "sail"}, {P: "ghost", A: "berry", B: "sail"}, {P: "crown", A: "rum", B: "dusk"}, {P: "key", A: "doubloon", B: "berry"}, {P: "fishbone", A: "dusk", B: "rum"}, {P: "moon", A: "rum", B: "doubloon"}, {P: "whale", A: "shallows", B: "rum"}, {P: "anchor", A: "lagoon", B: "sail"}, {P: "ship", A: "dusk", B: "lagoon"}}

func nextFlag(n int) protocol.Flag { return flags[n%len(flags)] }

// flagBesides finds a flag for a new friend that nobody around person flies yet.
func flagBesides(w *store.World, person string, more ...protocol.Flag) protocol.Flag {
	more = append(more, w.People[person].Flag)
	for _, c := range w.Crew[person] {
		more = append(more, w.Peer(c).Flag)
	}
	for _, f := range flags {
		if !slices.ContainsFunc(more, func(o protocol.Flag) bool { return o.P == f.P }) {
			return f
		}
	}
	return nextFlag(len(more))
}

func cleanFlag(f protocol.Flag) protocol.Flag {
	if !goodFlag(f) {
		return nextFlag(0)
	}
	return f
}

func goodFlag(f protocol.Flag) bool {
	return word.MatchString(f.P) && word.MatchString(f.A) && word.MatchString(f.B) && f.A != f.B
}

var number = regexp.MustCompile(`^\+?[0-9 ().*#-]{2,24}$`)

/* ---------- everybody ---------- */

func (s *Server) info(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	empty := len(s.world().Homes) == 0
	s.mu.Unlock()
	_, _, err := s.who(r)
	reply(w, map[string]any{"name": "ahoy", "version": s.cfg.Version, "protocol": protocol.Version, "needsSetup": empty, "signedIn": err == nil})
}

func (s *Server) renew(w http.ResponseWriter, r *http.Request, d store.Device, _ store.Person) {
	if d.Kind == "app" && r.Header.Get("Authorization") == "" {
		s.setKey(w, r, s.keyOf(r))
	}
	reply(w, map[string]bool{"ok": true})
}

// setLook stores how a phone looks and sounds. The app gives the words their
// meaning; the server only keeps them, so a new face needs no new server.
func (s *Server) setLook(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in map[string]string
	if !read(w, r, &in) {
		return
	}
	if !goodLook(in) {
		fail(w, http.StatusBadRequest, "look", "That look can’t be saved.")
		return
	}
	s.change(w, "save a look", func(tx *store.Tx) error {
		p, err := tx.Person(me.ID)
		if err != nil {
			return err
		}
		if p.Look["lock"] != "" { // a captain has locked it; only the Helm can change it
			return errLocked
		}
		delete(in, "lock")
		p.Look = in
		return tx.SavePerson(p)
	})
}

// told is an error with its own words for the person who asked.
type told struct {
	code     int
	why, say string
}

func (t told) Error() string { return t.say }

var errLocked = told{http.StatusForbidden, "locked", "A captain has locked how this phone looks."}

func goodLook(m map[string]string) bool {
	if len(m) > 60 {
		return false
	}
	for k, v := range m {
		if !word.MatchString(k) || len(v) > 60 {
			return false
		}
	}
	return true
}

func (s *Server) setPush(w http.ResponseWriter, r *http.Request, d store.Device, _ store.Person) {
	var in json.RawMessage
	if !read(w, r, &in) {
		return
	}
	sub := string(in)
	if sub == "null" {
		sub = ""
	}
	if len(sub) > 2000 {
		fail(w, http.StatusBadRequest, "push", "That can’t be saved.")
		return
	}
	s.change(w, "save a push subscription", func(tx *store.Tx) error {
		now, err := tx.Device(d.ID)
		if err != nil {
			return err
		}
		now.Push = sub
		return tx.SaveDevice(now)
	})
}

// change runs one change to the database and answers the request.
func (s *Server) change(w http.ResponseWriter, what string, f func(*store.Tx) error) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.save(what, f); err != nil {
		s.oops(w, err)
		return false
	}
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
	return true
}

/* ---------- messages ---------- */

// leaveMessage takes a recording from somebody whose call did not work. The
// ticket from that call says who it is for; nobody can leave one out of the blue.
func (s *Server) leaveMessage(w http.ResponseWriter, r *http.Request, d store.Device, me store.Person) {
	if r.Header.Get("Content-Type") != "audio/wav" {
		fail(w, http.StatusUnsupportedMediaType, "sound", "Send the message as a WAV file.")
		return
	}
	sound, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSound))
	seconds, ok := wavSeconds(sound)
	if err != nil || !ok || seconds > messageLong+5 {
		fail(w, http.StatusBadRequest, "sound", "That recording can’t be used.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tickets[d.ID]
	if !ok || time.Now().After(t.until) || t.caller != me.ID {
		fail(w, http.StatusForbidden, "ticket", "Call them first. You can leave a message if nobody answers.")
		return
	}
	delete(s.tickets, d.ID)
	unheard := 0
	for _, m := range s.messagesFor(t.person) {
		if !m.Heard {
			unheard++
		}
	}
	if unheard >= maxUnheard {
		fail(w, http.StatusInsufficientStorage, "full", "Their messages are full. Try calling again later.")
		return
	}
	m := store.Message{ID: store.NewID(), PersonID: t.person, From: t.from, Mime: "audio/wav", Seconds: seconds, Wave: wave(sound), Created: time.Now()}
	if err := s.save("keep a message", func(tx *store.Tx) error { return tx.AddMessage(m, sound) }); err != nil {
		s.oops(w, err)
		return
	}
	s.pushTo(t.person, push{Kind: "message", Title: "A message from " + t.from.Name, Flag: t.from.Flag}, 24*time.Hour)
	s.refreshSoon()
	reply(w, map[string]string{"id": m.ID})
}

// myMessage finds a message this phone may hear: its own, or for a captain, a child's.
func (s *Server) myMessage(id string, me store.Person) (m store.Message, err error) {
	err = s.db.Do(func(tx *store.Tx) (err error) {
		if m, err = tx.Message(id); err != nil {
			return err
		}
		if m.PersonID == me.ID {
			return nil
		}
		owner, err := tx.Person(m.PersonID)
		if err != nil {
			return err
		}
		if !me.Captain || owner.HomeID != me.HomeID || owner.Grown {
			return store.ErrNotFound
		}
		return nil
	})
	return m, err
}

func (s *Server) playMessage(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	m, err := s.myMessage(r.PathValue("id"), me)
	var b []byte
	if err == nil {
		err = s.db.Do(func(tx *store.Tx) (err error) { b, err = tx.MessageSound(m.ID); return err })
	}
	if err != nil {
		s.oops(w, err)
		return
	}
	w.Header().Set("Content-Type", m.Mime)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}

func (s *Server) hearMessage(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	m, err := s.myMessage(r.PathValue("id"), me)
	if err != nil {
		s.oops(w, err)
		return
	}
	if m.PersonID != me.ID { // a captain who listens in the Helm does not use it up for the child
		reply(w, map[string]bool{"ok": true})
		return
	}
	s.change(w, "mark a message", func(tx *store.Tx) error { return tx.HearMessage(m.ID) })
}

func (s *Server) deleteMessage(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	m, err := s.myMessage(r.PathValue("id"), me)
	if err != nil {
		s.oops(w, err)
		return
	}
	s.change(w, "delete a message", func(tx *store.Tx) error { return tx.DeleteMessage(m.ID) })
}

// wavSeconds checks that this really is a plain WAV recording, and its length.
func wavSeconds(b []byte) (int, bool) {
	if len(b) < 44 || string(b[0:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " {
		return 0, false
	}
	le := func(i int) int { return int(b[i]) | int(b[i+1])<<8 | int(b[i+2])<<16 | int(b[i+3])<<24 }
	format, rate, perSecond := int(b[20])|int(b[21])<<8, le(24), le(28)
	if (format != 1 && format != 7) || (rate != 8000 && rate != 16000) || perSecond < 8000 || perSecond > 32000 {
		return 0, false
	}
	n := (len(b) - 44 + perSecond - 1) / perSecond
	return n, n > 0
}

const waveLong = 48 // pieces in the picture of a message

// wave draws a recording as digits, 0 for silence and 9 for its loudest piece.
func wave(b []byte) string {
	x := b[44:]
	loud := func(i int) int { // mu-law: three bits of size, four of detail
		u := ^x[i]
		return (int(u&15)<<3+132)<<(u>>4&7) - 132
	}
	n := len(x)
	if b[20] == 1 { // plain 16-bit sound
		n /= 2
		loud = func(i int) int { return int(int16(uint16(x[2*i]) | uint16(x[2*i+1])<<8)) }
	}
	if n == 0 {
		return ""
	}
	var piece [waveLong]float64
	top := 400.0 // so that a silent recording does not look like shouting
	for i := range n {
		v := float64(loud(i))
		piece[i*waveLong/n] += v * v
	}
	for i := range piece {
		piece[i] = math.Sqrt(piece[i] * waveLong / float64(n))
		top = max(top, piece[i])
	}
	s := make([]byte, waveLong)
	for i, v := range piece {
		s[i] = '0' + byte(9*v/top+.5)
	}
	return string(s)
}

/* ---------- picking a flag, asking for something ---------- */

func (s *Server) setFlag(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in protocol.Flag
	if !read(w, r, &in) {
		return
	}
	if !goodFlag(in) {
		fail(w, http.StatusBadRequest, "flag", "That flag can’t be used. Pick two different colors.")
		return
	}
	s.change(w, "save a flag", func(tx *store.Tx) error {
		p, err := tx.Person(me.ID)
		if err != nil {
			return err
		}
		if p.Look["lock"] != "" {
			return errLocked
		}
		home, err := tx.People(me.HomeID)
		if err != nil {
			return err
		}
		for _, o := range home {
			if o.ID != me.ID && o.Flag.P == in.P {
				return told{http.StatusConflict, "flag", o.Name + " already flies that one. Pick another."}
			}
		}
		p.Flag, p.ChoseFlag = in, true
		return tx.SavePerson(p)
	})
}

// What a kid can ask the captains for.
const (
	askFriend = "friend"
	askTime   = "time"
	maxAsks   = 5
)

func (s *Server) ask(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct{ Kind, Name string }
	if !read(w, r, &in) {
		return
	}
	a := store.Ask{ID: store.NewID(), PersonID: me.ID, Kind: in.Kind, Name: cleanName(in.Name), Created: time.Now()}
	say := me.Name + " would like to call " + a.Name + "."
	switch {
	case me.Grown || (a.Kind != askFriend && a.Kind != askTime):
		fail(w, http.StatusBadRequest, "ask", "That can’t be asked here.")
		return
	case a.Kind == askFriend && a.Name == "":
		fail(w, http.StatusBadRequest, "name", "Please fill in a name.")
		return
	case a.Kind == askTime:
		a.Name, say = "", me.Name+" asks for more friend time today."
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	open := s.asksFor(me.ID)
	if slices.ContainsFunc(open, func(o protocol.Ask) bool { return o.Kind == a.Kind && strings.EqualFold(o.Name, a.Name) }) {
		fail(w, http.StatusConflict, "asked", "You already asked. A captain sees it at the Helm.")
		return
	}
	if len(open) >= maxAsks {
		fail(w, http.StatusConflict, "asked", "Wait until a captain has answered the other ones.")
		return
	}
	if err := s.save("ask the captains", func(tx *store.Tx) error { return tx.AddAsk(a) }); err != nil {
		s.oops(w, err)
		return
	}
	for _, c := range s.world().Captains(me.HomeID) {
		s.word(c.ID, "ask", say)
	}
	s.refreshSoon()
	reply(w, map[string]string{"id": a.ID})
}

func (s *Server) unask(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	s.change(w, "take a question back", func(tx *store.Tx) error {
		a, err := tx.Ask(r.PathValue("id"))
		if err != nil {
			return err
		}
		if a.PersonID != me.ID {
			return store.ErrNotFound
		}
		return tx.DeleteAsk(a.ID)
	})
}

// settleAsk closes a question from the captain's own home and tells the kid.
func (s *Server) settleAsk(me store.Person, id string, fits func(store.Ask) bool, why, say string) bool {
	var a store.Ask
	if s.db.Do(func(tx *store.Tx) (err error) { a, err = tx.Ask(id); return err }) != nil {
		return false
	}
	if p := s.world().People[a.PersonID]; p.HomeID != me.HomeID || !fits(a) {
		return false
	}
	if s.save("answer a question", func(tx *store.Tx) error { return tx.DeleteAsk(id) }) != nil {
		return false
	}
	if say == "" {
		say = me.Name + " said not now to " + a.Name + "."
		if a.Kind == askTime {
			say = me.Name + " said no more friend time today."
		}
	}
	s.word(a.PersonID, why, say)
	s.refreshSoon()
	return true
}

func (s *Server) sayNo(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.settleAsk(me, r.PathValue("id"), func(store.Ask) bool { return true }, "no", "") {
		s.oops(w, store.ErrNotFound)
		return
	}
	reply(w, map[string]bool{"ok": true})
}

// moreMinutes gives somebody more friend time, for today only.
func (s *Server) moreMinutes(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct{ Minutes int }
	if !read(w, r, &in) {
		return
	}
	if in.Minutes < 1 || in.Minutes > 240 {
		fail(w, http.StatusBadRequest, "minutes", "Give between 1 minute and 4 hours.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := r.PathValue("id")
	today := time.Now().In(s.world().Loc(me)).Format(time.DateOnly)
	if err := s.save("give more friend time", func(tx *store.Tx) error {
		p, err := tx.Person(id)
		if err != nil {
			return err
		}
		if p.HomeID != me.HomeID || p.Rules.DailyMinutes == 0 {
			return store.ErrNotFound
		}
		if p.Rules.ExtraDay != today {
			p.Rules.ExtraDay, p.Rules.Extra = today, 0
		}
		p.Rules.Extra = min(p.Rules.Extra+in.Minutes, 24*60)
		return tx.SavePerson(p)
	}); err != nil {
		s.oops(w, err)
		return
	}
	say := fmt.Sprintf("%s gave you %d more minutes with friends today.", me.Name, in.Minutes)
	answered := false
	for _, a := range s.asksFor(id) {
		if a.Kind == askTime {
			answered = s.settleAsk(me, a.ID, func(store.Ask) bool { return true }, "yes", say) || answered
		}
	}
	if !answered {
		s.word(id, "yes", say)
	}
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

/* ---------- the Helm ---------- */

func (s *Server) editHome(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct {
		Name, TZ              *string
		KeepLog, KeepMessages *int
	}
	if !read(w, r, &in) {
		return
	}
	s.change(w, "save the home", func(tx *store.Tx) error {
		h, err := tx.Home(me.HomeID)
		if err != nil {
			return err
		}
		if in.Name != nil && cleanName(*in.Name) != "" {
			h.Name = cleanName(*in.Name)
		}
		if in.TZ != nil && *in.TZ != "" && *in.TZ != "Local" {
			if _, err := time.LoadLocation(*in.TZ); err == nil {
				h.TZ = *in.TZ
			}
		}
		if in.KeepLog != nil {
			h.KeepLog = min(max(*in.KeepLog, 0), 365)
		}
		if in.KeepMessages != nil {
			h.KeepMessages = min(max(*in.KeepMessages, 0), 365)
		}
		return tx.SaveHome(h)
	})
}

// bell calls the family to supper: one ring on every phone of the home.
func (s *Server) bell(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct{ Say string }
	if !read(w, r, &in) {
		return
	}
	say := clip(in.Say, 60)
	if say == "" {
		say = "Supper’s ready!"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, p := range s.world().People {
		if p.HomeID != me.HomeID || (p.Grown && !p.Captain) {
			continue
		}
		for q := range s.phones {
			if q.person == p.ID && q.tab != "" {
				q.send(protocol.Down{Type: protocol.Bell, Say: say})
				n++
			}
		}
		s.pushTo(p.ID, push{Kind: "bell", Title: say}, 10*time.Minute)
	}
	reply(w, map[string]int{"phones": n})
}

func (s *Server) addChild(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct {
		Name string
		Flag *protocol.Flag // left out: they pick it on their own phone
	}
	if !read(w, r, &in) {
		return
	}
	p := store.Person{ID: store.NewID(), HomeID: me.HomeID, Name: cleanName(in.Name), Rules: rules.Default(), AlsoRing: true, TakesMessages: true}
	if p.Name == "" {
		fail(w, http.StatusBadRequest, "name", "Please fill in a name.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.room(w, me.HomeID) {
		return
	}
	wd := s.world()
	if in.Flag != nil {
		p.Flag = cleanFlag(*in.Flag)
	} else {
		var near []protocol.Flag
		for _, o := range wd.People {
			if o.HomeID == me.HomeID {
				near = append(near, o.Flag)
			}
		}
		p.Flag = flagBesides(wd, me.ID, near...)
	}
	if err := s.save("add a child", func(tx *store.Tx) error { return s.addPerson(tx, wd, p) }); err != nil {
		s.oops(w, err)
		return
	}
	s.refreshSoon()
	reply(w, map[string]string{"id": p.ID})
}

// mine loads a person of the captain's own home and runs f in the same transaction.
func (s *Server) mine(w http.ResponseWriter, r *http.Request, me store.Person, what string, f func(*store.Tx, store.Person) error) bool {
	return s.change(w, what, func(tx *store.Tx) error {
		p, err := tx.Person(r.PathValue("id"))
		if err != nil {
			return err
		}
		if p.HomeID != me.HomeID {
			return store.ErrNotFound
		}
		return f(tx, p)
	})
}

func (s *Server) editPerson(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct {
		Name                             *string
		Flag                             *protocol.Flag
		AlsoRing, TakesMessages, Captain *bool
		Look                             map[string]string
	}
	if !read(w, r, &in) {
		return
	}
	if in.Look != nil && !goodLook(in.Look) {
		fail(w, http.StatusBadRequest, "look", "That look can’t be saved.")
		return
	}
	s.mine(w, r, me, "save a person", func(tx *store.Tx, p store.Person) error {
		if in.Name != nil && cleanName(*in.Name) != "" {
			p.Name = cleanName(*in.Name)
		}
		if in.Flag != nil {
			p.Flag = cleanFlag(*in.Flag)
		}
		if in.AlsoRing != nil {
			p.AlsoRing = *in.AlsoRing && !p.Grown
		}
		if in.TakesMessages != nil {
			p.TakesMessages = *in.TakesMessages
		}
		if in.Look != nil {
			p.Look = in.Look
		}
		// A captain cannot lock themselves out; another captain has to do that.
		if in.Captain != nil && p.Grown && p.ID != me.ID {
			p.Captain = *in.Captain
		}
		return tx.SavePerson(p)
	})
}

func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	id := r.PathValue("id")
	if id == me.ID {
		fail(w, http.StatusConflict, "yourself", "You can’t remove yourself. Another captain can.")
		return
	}
	if s.mine(w, r, me, "remove a person", func(tx *store.Tx, p store.Person) error { return tx.DeletePerson(p.ID) }) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.dropPhones(func(p *phone) bool { return p.person == id })
		s.checkCalls()
	}
}

// dropPhones tells phones that they were removed, and lets them go.
func (s *Server) dropPhones(gone func(*phone) bool) {
	for p := range s.phones {
		if gone(p) {
			p.send(protocol.Down{Type: protocol.Unpaired, Say: "This phone was removed from its Ahoy home."})
			p.kick()
		}
	}
}

// checkCalls ends calls between people who may not know each other any more.
func (s *Server) checkCalls() {
	w := s.world()
	for _, c := range s.calls {
		to := c.who
		if to == nil && len(c.callees) > 0 {
			to = c.callees[0]
		}
		if c.help || to == nil {
			continue
		}
		ok := true
		if c.caller != "" {
			if _, there := w.People[c.caller]; !there {
				ok = false
			} else if to.seen.Contact != "" {
				_, ok = w.Contact(c.caller, to.seen.Contact)
			}
		}
		if ok && to.person != "" && to.over == nil && to.peer.Contact != "" {
			_, ok = w.Contact(to.person, to.peer.Contact)
		}
		if !ok {
			s.end(c, nil, protocol.WhyRemoved)
		}
	}
}

func (s *Server) setRules(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in rules.Rules
	if !read(w, r, &in) {
		return
	}
	if err := in.Check(); err != nil {
		fail(w, http.StatusBadRequest, "rules", "Those hours don’t add up. Each day needs hours from midnight to midnight.")
		return
	}
	s.mine(w, r, me, "save the hours", func(tx *store.Tx, p store.Person) error {
		in.HushUntil, in.HushFriends = p.Rules.HushUntil, p.Rules.HushFriends
		in.ExtraDay, in.Extra = p.Rules.ExtraDay, p.Rules.Extra
		p.Rules = in
		return tx.SavePerson(p)
	})
}

func (s *Server) hush(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct {
		Minutes int
		Friends bool
	}
	if !read(w, r, &in) {
		return
	}
	s.mine(w, r, me, "hush a phone", func(tx *store.Tx, p store.Person) error {
		p.Rules.HushUntil, p.Rules.HushFriends = time.Time{}, false
		if in.Minutes > 0 {
			p.Rules.HushUntil, p.Rules.HushFriends = time.Now().Add(time.Duration(min(in.Minutes, 7*24*60))*time.Minute).Truncate(time.Second), in.Friends
		}
		return tx.SavePerson(p)
	})
}

/* ---------- crew ---------- */

type contactIn struct {
	Name            *string
	Flag            *protocol.Flag
	Grown           *bool
	In, Out, Always *bool
	Max             *int
	Number, Line    *string
	Person          string // for a new contact: somebody in this home
}

func (in contactIn) apply(c *store.Contact) {
	set := func(to *bool, v *bool) {
		if v != nil {
			*to = *v
		}
	}
	if in.Name != nil {
		c.Name = cleanName(*in.Name)
	}
	if in.Flag != nil {
		c.Flag = cleanFlag(*in.Flag)
	}
	if c.PersonID == "" {
		set(&c.Grown, in.Grown)
	}
	set(&c.In, in.In)
	set(&c.Out, in.Out)
	set(&c.Always, in.Always)
	if in.Max != nil {
		c.Max = min(max(*in.Max, 0), 600)
	}
}

func (s *Server) addContact(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in contactIn
	if !read(w, r, &in) {
		return
	}
	s.mu.Lock()
	wd := s.world()
	s.mu.Unlock()
	c := store.Contact{ID: store.NewID(), OwnerID: r.PathValue("id"), In: true, Out: true, Grown: true}
	if len(wd.Crew[c.OwnerID]) >= maxCrew {
		fail(w, http.StatusConflict, "full", "This crew is full.")
		return
	}
	if in.Person != "" {
		other, ok := wd.People[in.Person]
		if !ok || other.HomeID != me.HomeID || other.ID == c.OwnerID {
			fail(w, http.StatusBadRequest, "person", "Choose somebody from this home.")
			return
		}
		s.mine(w, r, me, "add to a crew", func(tx *store.Tx, p store.Person) error { return befriend(tx, p, other, other.Captain) })
		return
	}
	in.apply(&c)
	if in.Number == nil || !number.MatchString(*in.Number) || c.Name == "" {
		fail(w, http.StatusBadRequest, "number", "Fill in a name and a phone number.")
		return
	}
	line, ok := pickLine(wd, me.HomeID, in.Line)
	if !ok {
		fail(w, http.StatusBadRequest, "line", "Connect a phone line first. Then you can add phone numbers.")
		return
	}
	c.LineID, c.Number = line.ID, fullNumber(*in.Number, line.Country)
	if s.emergency[c.Number] || len(c.Number) < 2 {
		fail(w, http.StatusBadRequest, "number", "That number can’t be in a crew.")
		return
	}
	if _, twice := wd.KnowsNumber(c.OwnerID, c.Number); twice {
		fail(w, http.StatusConflict, "number", "That number is in the crew already.")
		return
	}
	if c.Flag == (protocol.Flag{}) {
		c.Flag = nextFlag(len(wd.Crew[c.OwnerID]))
	}
	s.mine(w, r, me, "add to a crew", func(tx *store.Tx, _ store.Person) error { return tx.AddContact(c) })
}

func pickLine(w *store.World, home string, id *string) (store.Line, bool) {
	if id != nil && *id != "" {
		l, ok := w.Lines[*id]
		return l, ok && l.HomeID == home
	}
	ids := slices.Sorted(maps.Keys(w.Lines))
	for _, i := range ids {
		if w.Lines[i].HomeID == home {
			return w.Lines[i], true
		}
	}
	return store.Line{}, false
}

// lineOf is the line that reaches a number. When the one it was made for is gone,
// any other line of the home will do.
func lineOf(w *store.World, c store.Contact, home string) (store.Line, bool) {
	if l, ok := pickLine(w, home, &c.LineID); ok {
		return l, true
	}
	return pickLine(w, home, nil)
}

// myContact loads a contact from the crew of somebody in the captain's home.
func myContact(tx *store.Tx, id string, me store.Person) (store.Contact, error) {
	c, err := tx.Contact(id)
	if err != nil {
		return c, err
	}
	owner, err := tx.Person(c.OwnerID)
	if err == nil && owner.HomeID != me.HomeID {
		err = store.ErrNotFound
	}
	return c, err
}

func (s *Server) editContact(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in contactIn
	if !read(w, r, &in) {
		return
	}
	s.change(w, "save a contact", func(tx *store.Tx) error {
		c, err := myContact(tx, r.PathValue("id"), me)
		if err != nil {
			return err
		}
		in.apply(&c)
		if c.PersonID == "" && in.Number != nil && number.MatchString(*in.Number) {
			l, err := tx.Line(c.LineID)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			if n := fullNumber(*in.Number, l.Country); len(n) > 1 && !s.emergency[n] {
				c.Number = n
			}
		}
		return tx.SaveContact(c)
	})
}

func (s *Server) deleteContact(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	if s.change(w, "remove from a crew", func(tx *store.Tx) error {
		c, err := myContact(tx, r.PathValue("id"), me)
		if err != nil {
			return err
		}
		if err := tx.DeleteContact(c.ID); err != nil {
			return err
		}
		// Inside one home both sides go. Another family's side is theirs to change;
		// it shows them that the other family has taken its yes back.
		if back, err := tx.ContactOf(c.PersonID, c.OwnerID); err == nil && c.PersonID != "" {
			if other, err := tx.Person(c.PersonID); err == nil && other.HomeID == me.HomeID {
				return tx.DeleteContact(back.ID)
			}
		}
		return nil
	}) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.checkCalls()
	}
}

func (s *Server) orderCrew(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in []string
	if !read(w, r, &in) {
		return
	}
	s.mine(w, r, me, "sort a crew", func(tx *store.Tx, p store.Person) error {
		crew, err := tx.Contacts(p.ID)
		if err != nil {
			return err
		}
		place := func(c store.Contact) int {
			if i := slices.Index(in, c.ID); i >= 0 {
				return i
			}
			return len(in) + c.Pos
		}
		slices.SortStableFunc(crew, func(a, b store.Contact) int { return place(a) - place(b) })
		for i, c := range crew {
			c.Pos = i
			if err := tx.SaveContact(c); err != nil {
				return err
			}
		}
		return nil
	})
}

/* ---------- phones, invites, calls ---------- */

func (s *Server) editDevice(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct{ Name string }
	if !read(w, r, &in) {
		return
	}
	s.change(w, "rename a phone", func(tx *store.Tx) error {
		d, err := myDevice(tx, r.PathValue("id"), me)
		if err != nil {
			return err
		}
		if n := cleanName(in.Name); n != "" {
			d.Name = n
		}
		return tx.SaveDevice(d)
	})
}

func myDevice(tx *store.Tx, id string, me store.Person) (store.Device, error) {
	d, err := tx.Device(id)
	if err != nil {
		return d, err
	}
	p, err := tx.Person(d.PersonID)
	if err == nil && p.HomeID != me.HomeID {
		err = store.ErrNotFound
	}
	return d, err
}

// deleteDevice unpairs a phone. A captain can unpair any phone of the home; a
// grown-up can sign out the phone in their hand; a child has to ask.
func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request, this store.Device, me store.Person) {
	id := r.PathValue("id")
	if !me.Captain && (id != this.ID || !me.Grown) {
		fail(w, http.StatusForbidden, "captain", "Ask a grown-up to remove this phone in the Helm.")
		return
	}
	if id == this.ID {
		s.setKey(w, r, "")
	}
	if s.change(w, "remove a phone", func(tx *store.Tx) error {
		d, err := myDevice(tx, id, me)
		if err != nil {
			return err
		}
		return tx.DeleteDevice(d.ID)
	}) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.dropPhones(func(p *phone) bool { return p.device.ID == id })
	}
}

func (s *Server) inviteDelete(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	s.change(w, "take back an invite", func(tx *store.Tx) error {
		list, err := tx.Invites(me.HomeID)
		if err != nil {
			return err
		}
		for _, i := range list {
			if i.ID == r.PathValue("id") {
				return tx.DeleteInvite(i.ID)
			}
		}
		return store.ErrNotFound
	})
}

// myCall finds a running call that a child of this home is part of.
func (s *Server) myCall(id string, me store.Person) *call {
	c := s.calls[id]
	if c == nil {
		return nil
	}
	for _, p := range s.world().People {
		if p.HomeID == me.HomeID && len(s.liveFor(c, map[string]bool{p.ID: true})) > 0 {
			return c
		}
	}
	return nil
}

func (s *Server) endCall(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.myCall(r.PathValue("id"), me)
	if c == nil {
		s.oops(w, store.ErrNotFound)
		return
	}
	s.end(c, nil, protocol.WhyCaptain)
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) moreTime(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct{ Minutes int }
	if !read(w, r, &in) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.myCall(r.PathValue("id"), me)
	if c == nil {
		s.oops(w, store.ErrNotFound)
		return
	}
	s.more(c, me.HomeID, time.Duration(min(max(in.Minutes, 1), 60))*time.Minute)
	reply(w, map[string]bool{"ok": true})
}

/* ---------- lines ---------- */

type lineIn struct {
	Name, Server, Transport, User, AuthUser, Password, CallerID, Country, Prefix, Address *string
	Register, Emergency                                                                   *bool
	Rings                                                                                 []string
}

var (
	hostPort = regexp.MustCompile(`^[A-Za-z0-9.-]{1,200}(:[0-9]{1,5})?$`)
	prefix   = regexp.MustCompile(`^\+?[0-9*#]{0,8}$`)
)

func (in lineIn) apply(l *store.Line, wd *store.World) string {
	text := func(to *string, v *string, n int) {
		if v != nil {
			*to = strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return -1
				}
				return r
			}, clip(*v, n))
		}
	}
	text(&l.Name, in.Name, 30)
	text(&l.Server, in.Server, 200)
	text(&l.User, in.User, 80)
	text(&l.AuthUser, in.AuthUser, 80)
	text(&l.CallerID, in.CallerID, 40)
	text(&l.Address, in.Address, 160)
	if in.Password != nil && *in.Password != "" {
		text(&l.Password, in.Password, 200)
	}
	if in.Country != nil {
		l.Country = onlyDigits(clip(*in.Country, 4))
	}
	if in.Prefix != nil {
		l.Prefix = strings.TrimSpace(*in.Prefix)
	}
	if in.Transport != nil {
		l.Transport = *in.Transport
	}
	if in.Register != nil {
		l.Register = *in.Register
	}
	if in.Rings != nil {
		l.Rings = nil
		for _, id := range in.Rings {
			if p, ok := wd.People[id]; ok && p.HomeID == l.HomeID && !slices.Contains(l.Rings, id) {
				l.Rings = append(l.Rings, id)
			}
		}
	}
	// 911 stays off until a captain has typed the address and says the test call worked.
	if in.Emergency != nil {
		l.Emergency = *in.Emergency
	}
	if len(strings.Fields(l.Address)) < 3 {
		l.Emergency = false
	}
	switch {
	case l.Name == "":
		return "Give the line a name."
	case !hostPort.MatchString(l.Server):
		return "The server looks like sip.example.com or 192.168.1.20:5060."
	case l.Transport != "udp" && l.Transport != "tcp" && l.Transport != "tls":
		return "Choose UDP, TCP or TLS."
	case !prefix.MatchString(l.Prefix):
		return "Dial first takes digits, * and #, or a + in front."
	case l.User == "" || strings.ContainsAny(l.User+l.AuthUser+l.CallerID, " <>\"@;"):
		return "Fill in the user name, without spaces or @."
	}
	return ""
}

// ownerOnly refuses captains of the other families. A line makes this server open
// connections from inside its own network, so it is up to the home that runs it.
func (s *Server) ownerOnly(w http.ResponseWriter, me store.Person) bool {
	if s.world().Owner == me.HomeID {
		return true
	}
	fail(w, http.StatusForbidden, "owner", "Only the family that runs this server can do that.")
	return false
}

// deleteHome takes another family off the server, with everything they have here.
func (s *Server) deleteHome(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := r.PathValue("id")
	if !s.ownerOnly(w, me) {
		return
	}
	if id == me.HomeID {
		fail(w, http.StatusConflict, "yourself", "This is your own home.")
		return
	}
	if err := s.save("remove a family", func(tx *store.Tx) error { return tx.DeleteHome(id) }); err != nil {
		s.oops(w, err)
		return
	}
	s.dropPhones(func(p *phone) bool { return p.home == id })
	s.checkCalls()
	s.syncLines()
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) addLine(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in lineIn
	if !read(w, r, &in) {
		return
	}
	l := store.Line{ID: store.NewID(), HomeID: me.HomeID, Transport: "udp", Country: "1", Register: true}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ownerOnly(w, me) {
		return
	}
	if say := in.apply(&l, s.world()); say != "" {
		fail(w, http.StatusBadRequest, "line", say)
		return
	}
	if err := s.save("add a line", func(tx *store.Tx) error { return tx.AddLine(l) }); err != nil {
		s.oops(w, err)
		return
	}
	s.syncLines()
	s.refreshSoon()
	reply(w, map[string]string{"id": l.ID})
}

func (s *Server) editLine(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in lineIn
	if !read(w, r, &in) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ownerOnly(w, me) {
		return
	}
	l, ok := s.world().Lines[r.PathValue("id")]
	if !ok || l.HomeID != me.HomeID {
		s.oops(w, store.ErrNotFound)
		return
	}
	if say := in.apply(&l, s.world()); say != "" {
		fail(w, http.StatusBadRequest, "line", say)
		return
	}
	if err := s.save("save a line", func(tx *store.Tx) error { return tx.SaveLine(l) }); err != nil {
		s.oops(w, err)
		return
	}
	s.syncLines()
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) deleteLine(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	if s.change(w, "remove a line", func(tx *store.Tx) error {
		l, err := tx.Line(r.PathValue("id"))
		if err != nil || l.HomeID != me.HomeID {
			return store.ErrNotFound
		}
		return tx.DeleteLine(l.ID)
	}) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.syncLines()
	}
}
