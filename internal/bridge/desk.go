package bridge

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pion/rtp"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/voices"
	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

// How an old telephone behaves.
const (
	tick       = 20 * time.Millisecond
	ahead      = 200 * time.Millisecond // of sound that is always queued
	keyWait    = 1500 * time.Millisecond
	numberWait = 3 * time.Second  // when more digits may come
	enterWait  = 3 * time.Second  // a pound key this soon after a number belongs to it
	insteadFor = 10 * time.Second // after answering, 911 can still be dialed
	restAfter  = 45 * time.Second // of dial tone without a digit
	restSooner = 12 * time.Second // the same after a call. An answering machine records until we let go
	bellFor    = 4 * time.Second  // the supper bell
	helloFor   = 40 * time.Second // the bell of a new box
	newsTries  = 30               // when the handset lies next to the telephone while there is news
	askAgain   = 10 * time.Second // when the server of our own box isn't there yet
	joinTries  = 25 * time.Second // without a server before a broken call is over
	longest    = 60 * media.Rate  // of a message
	shortest   = media.Rate       // of a message worth sending
	clickOff   = media.Rate / 5   // the end of a recording is the handset going down
)

var newsAgain = 20 * time.Second // between those tries

// phase is what the handset is doing while it is up.
type phase int

const (
	down      phase = iota // handset down
	ready                  // may dial; dial tone or a sentence plays
	trying                 // a call goes out
	joining                // answered, looking for the other phone
	live                   // talking
	recording              // leaving a message
	greeting               // the box is new here: it says where to go on
	pairing                // the telephone is new here: the numbers are read out
	resting                // left off the hook
)

// desk is the operator behind one telephone. Everything runs on one goroutine,
// so what a hand does and what the server says are handled one at a time.
type desk struct {
	b    *Bridge
	api  *api // speaks for this telephone
	line line.Line
	log  *slog.Logger
	news chan any

	link    *link
	stop    context.CancelFunc // ends the link
	online  bool
	missing bool            // the adapter or the telephone is gone
	away    bool            // the telephone may be back in a moment
	phone   *protocol.Phone // what the server last said about this phone

	phase  phase
	digits string
	dialed time.Time // the last number
	ref    string    // of the call that is being set up
	call   string
	joined time.Time // somebody answered, and 911 may take the place of that call
	keyed  string    // since then
	talked bool      // the call was live
	broke  bool      // the sound is lost; a new path may come
	leg    *media.Leg
	lost   lost // the server may still hold a call for this telephone
	flow   flow
	over   []byte // mixed over the far voice

	rings  []ringing // who wants to talk while the handset is down, first come first
	belled string    // the call the bell rings for, or one of those below
	ring   int       // counts the times it rang without a call
	owed   bool      // there was news, and nobody could hear it
	tries  int       // how often it was tried again since then

	play     []step // sentences to come, in order
	loop     []byte // plays when there is nothing else
	timer    *time.Timer
	rec      []byte
	pair     context.CancelFunc
	code     string
	played   map[string]bool // messages that were played since the handset came up
	fetching string          // the message that is on its way
}

// What the bell can ring for besides a call.
const (
	supper = "supper"
	hello  = "hello"
	tide   = "tide" // news about the Wi-Fi
)

// called is true while the bell rings because somebody calls.
func (d *desk) called() bool {
	return d.belled != "" && d.belled != supper && d.belled != hello && d.belled != tide
}

type ringing struct {
	call string
	peer protocol.Peer
}

// lost is a call that was not connected yet when the server went away.
type lost struct{ ref, call string }

// step is one piece of sound, and what to do when it has been heard.
type step struct {
	sound []byte
	then  func()
}

// News that a desk gives itself.
type (
	voice struct {
		leg *media.Leg
		p   *rtp.Packet
	}
	legSays struct {
		leg   *media.Leg
		state string
	}
	paired struct {
		key, code string
		err       error
	}
	fetched struct {
		id    string
		sound []byte
	}
	timeUp   struct{ t *time.Timer }
	rungOut  struct{ ring int }
	sayHello struct{}
	onceMore struct{} // is there still news that nobody could hear?
	waitHere struct{} // time to tell our own box's server about this telephone
)

func (d *desk) run(ctx context.Context) {
	defer d.close()
	if key := d.key(); key != "" {
		d.connect(ctx, key)
	} else {
		d.isNew(ctx, slog.LevelInfo, "a new telephone: lift the handset and it says what to do")
		d.waitInHelm(ctx)
		d.greetWith(d.welcome())
	}
	beat := time.NewTicker(tick)
	beat.Stop()
	defer beat.Stop()
	beating := false
	d.note()
	for {
		if on := d.phase != down; on != beating {
			beating = on
			if on {
				beat.Reset(tick)
			} else {
				beat.Stop()
			}
		}
		select {
		case <-ctx.Done():
			return
		case e, ok := <-d.line.Events():
			if !ok {
				return
			}
			d.hand(ctx, e)
		case f := <-d.line.Audio():
			d.mouth(f)
		case <-beat.C:
			d.sound()
		case x := <-d.news:
			d.hear(ctx, x)
		}
		d.note()
	}
}

// key is what the server knows this telephone by, or nothing when it is new.
func (d *desk) key() string {
	if own, ok := d.line.(line.Keyed); ok {
		key, known := own.Key()
		if !known {
			return ""
		}
		return key
	}
	return d.b.keys.get(d.line.ID(), d.b.api.base)
}

// keep remembers that key, or forgets it when it is empty.
func (d *desk) keep(key string) error {
	if _, ok := d.line.(line.Keyed); ok {
		return nil // it does so itself
	}
	return d.b.keys.set(d.line.ID(), d.b.api.base, key)
}

func (d *desk) note() {
	d.b.note(Telephone{ID: d.line.ID(), Sign: d.sign(), Here: !d.missing, Up: d.phase != down, Keys: !d.bare(), Ours: d.link != nil})
}

func (d *desk) sign() Sign {
	switch {
	case d.belled != "":
		return Ringing
	case d.missing:
		return Trouble
	case !d.online:
		return Starting
	}
	return Ready
}

func (d *desk) close() {
	d.finishMessage() // nobody can put the handset down any more, and what they said shouldn't be lost
	d.line.StopRing()
	if d.pair != nil {
		d.pair()
	}
	if d.stop != nil {
		if d.call != "" {
			d.hangUp()
			time.Sleep(200 * time.Millisecond) // so that it reaches the server
		}
		d.stop()
	}
}

func (d *desk) connect(ctx context.Context, key string) {
	if d.stop != nil {
		d.stop()
	}
	ctx, d.stop = context.WithCancel(context.WithoutCancel(ctx)) // close ends it, after a last hang-up
	d.link = &link{api: d.api, key: key, bare: d.bare, tab: strconv.FormatUint(rand.Uint64(), 36), app: d.b.cfg.App, log: d.log, news: d.news}
	go d.link.run(ctx)
}

// bare is whether the telephone has no keys to dial with, not even 911.
func (d *desk) bare() bool {
	l, may := d.line.(line.Keyless)
	return may && l.Keyless()
}

func (d *desk) send(m protocol.Up) bool { return d.link != nil && d.link.send(m) }

// later sends x back to this desk after a while, unless the timer was replaced.
func (d *desk) later(after time.Duration) {
	d.quiet()
	var t *time.Timer
	set := make(chan struct{})
	t = time.AfterFunc(after, func() {
		<-set
		select {
		case d.news <- timeUp{t}:
		case <-d.b.done:
		}
	})
	d.timer = t
	close(set)
}

func (d *desk) quiet() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

/* ---------- what the ear hears ---------- */

// say stops whatever plays and says something new. loop follows it.
func (d *desk) say(loop []byte, steps ...step) {
	d.line.Flush()
	d.play, d.loop = steps, loop
	d.sound()
}

// sound keeps a little sound queued at the telephone, and moves on in the list.
func (d *desk) sound() {
	if d.phase == down || d.phase == live {
		return
	}
	for {
		left := d.line.Queued()
		if len(d.play) == 0 {
			if left < ahead && len(d.loop) > 0 {
				d.line.Play(d.loop)
			}
			return
		}
		s := &d.play[0]
		if s.sound != nil {
			if left > ahead {
				return
			}
			d.line.Play(s.sound)
			s.sound = nil
			continue
		}
		if s.then != nil && left > 0 {
			return // it must be heard to the end first
		}
		then := s.then
		d.play = d.play[1:]
		if then != nil {
			then()
			return
		}
	}
}

// again lets somebody dial, after a sentence if there is one.
func (d *desk) again(first ...step) {
	d.phase, d.digits, d.call, d.ref = ready, "", "", ""
	d.later(restAfter)
	loop := dialTone
	if !d.online {
		loop = offHook
	}
	d.say(loop, first...)
}

// letGo ends the call of a handset that nobody hangs up, where the telephone can do that.
func (d *desk) letGo() {
	if l, ok := d.line.(interface{ Release() }); ok {
		l.Release()
	}
}

/* ---------- what the hand does ---------- */

func (d *desk) hand(ctx context.Context, e line.Event) {
	d.log.Debug("telephone", "did", e.Kind, "digit", string(e.Digit), "why", e.Why)
	switch e.Kind {
	case line.Lift, line.Answer:
		d.lift(ctx)
	case line.Digit:
		d.digit(e.Digit)
	case line.Hang:
		d.hang()
	case line.Ringing:
		if d.called() {
			d.send(protocol.Up{Type: protocol.Media, Call: d.belled, State: "ringing"})
		}
	case line.RingFailed:
		d.log.Warn("the bell did not ring", "why", e.Why)
		if d.called() {
			state := "failed"
			if e.Why == "busy" { // the handset lies next to the telephone
				state = "busy"
			}
			d.send(protocol.Up{Type: protocol.Media, Call: d.belled, State: state})
			d.rings = slices.DeleteFunc(d.rings, func(r ringing) bool { return r.call == d.belled })
		}
		if (d.belled == hello || d.belled == tide) && e.Why == "busy" {
			d.owed = true
			if d.tries++; d.tries <= newsTries {
				time.AfterFunc(newsAgain, func() {
					select {
					case d.news <- onceMore{}:
					case <-d.b.done:
					}
				})
			}
		}
		d.belled = ""
	case line.Lost:
		d.log.Warn("the telephone is gone", "why", e.Why)
		d.missing = true
		d.hang()
		d.rings, d.belled = nil, ""
		if d.stop != nil {
			d.stop()
			d.stop, d.online = nil, false
		}
	case line.Keys: // even during a call: the Helm says who can call 911
		if d.link != nil {
			d.link.send(d.link.hello())
		}
	case line.Away:
		d.away = true
		d.alone()
	case line.Ready:
		d.missing, d.away = false, false
		if d.link != nil && d.stop == nil {
			d.connect(ctx, d.link.key)
		}
	}
}

func (d *desk) lift(ctx context.Context) {
	if d.phase != down {
		return
	}
	d.played = map[string]bool{}
	gather, news := d.belled == supper, d.belled == tide || d.owed
	d.belled, d.owed = "", d.owed && len(d.rings) > 0
	d.joined = time.Time{}
	d.line.StopRing()
	at, wifi := d.welcome(), d.wifi()
	if !news && (wifi == WifiOn || wifi == WifiWait && d.link != nil) {
		wifi = "" // all is well, or nearly
	}
	switch {
	case d.link == nil && at != nil:
		d.greet(at)
	case d.link == nil && wifi != "":
		d.phase = pairing
		steps := []step{{sound: d.about(wifi)}}
		if wifi == WifiOn {
			steps = append(steps, step{then: func() { d.introduce(ctx) }})
		}
		d.say(offHook, steps...)
	case d.link == nil:
		d.phase = pairing
		d.introduce(ctx)
	case len(d.rings) > 0:
		r := d.rings[0]
		d.rings = d.rings[1:]
		d.phase, d.call = joining, r.call
		if !r.peer.Help || r.peer.Via != "number" { // unless that is 911 calling back
			d.joined, d.keyed = time.Now(), ""
		}
		d.say(nil)
		if !d.send(protocol.Up{Type: protocol.Answer, Call: r.call}) {
			d.again(step{sound: words("no-server")})
		}
	case gather:
		d.again(step{sound: words("bell")})
	case wifi != "":
		d.again(step{sound: d.about(wifi)})
	case !d.online:
		d.again(step{sound: words("no-server")})
	default:
		d.again()
		d.messages(false)
	}
}

func (d *desk) hang() {
	if d.phase == down {
		return
	}
	d.finishMessage()
	d.hangUp()
	d.phase, d.play, d.loop, d.digits, d.fetching = down, nil, nil, "", ""
	d.quiet()
	d.line.Flush()
	d.ringNext()
	if d.owed && d.belled == "" {
		d.owed = false
		d.hello()
	}
}

// alone tells the server that nobody may be waiting for this call any more. It goes on in the app for a moment, but the
// server doesn't start to call a backup number, or stops if that is still ringing.
func (d *desk) alone() {
	if d.away && d.phase == trying && d.call != "" {
		d.send(protocol.Up{Type: protocol.Media, Call: d.call, State: "away"})
	}
}

// hangUp ends the call, if there is one.
func (d *desk) hangUp() {
	if d.call != "" {
		d.send(protocol.Up{Type: protocol.HangUp, Call: d.call})
	}
	d.drop()
}

// drop forgets the call and its sound.
func (d *desk) drop() {
	if d.leg != nil {
		d.leg.Close()
		d.leg = nil
	}
	d.call, d.ref, d.talked, d.broke, d.over, d.lost = "", "", false, false, nil, lost{}
	d.flow = flow{}
}

// emergency is whether this is the number for help. Nobody should wait for that, even to hear that this phone can't.
func (d *desk) emergency(digits string) bool {
	return digits == "911" || digits != "" && d.phone != nil && digits == d.phone.EmergencyNumber
}

// instead calls 911 in the place of a call that was just answered: whoever needs it may find the telephone ringing, and
// the first of those keys answers. Where this telephone can't do that the call goes on, because the one who called may help.
func (d *desk) instead(c byte) bool {
	if d.phone == nil || time.Since(d.joined) > insteadFor {
		return false
	}
	d.keyed += string(c)
	number := cmp.Or(d.phone.EmergencyNumber, "911")
	if d.keyed != number && (d.phone.EmergencyNumber == "" || d.keyed[1:] != number) { // the first key may only have answered
		return false
	}
	switch d.phase {
	case joining, live:
		if !d.online || !d.phone.Emergency || d.phone.EmergencyDown {
			return false
		}
		d.log.Info("this is a call for help, so the other call ends")
		d.hangUp()
	case ready, resting: // the other side has hung up between two of the keys
	default:
		return false
	}
	d.digits = number
	d.dial()
	return true
}

func (d *desk) digit(c byte) {
	if c == '#' && d.digits == "" && time.Since(d.dialed) < enterWait {
		return // the number went out by itself already, and now somebody may hear why it can't be called
	}
	if c == '#' && d.digits == "" && d.openWifi() {
		return
	}
	if d.instead(c) || d.phase != ready && d.phase != resting {
		return // in a call the tones reach the other side by themselves
	}
	if d.phase == resting {
		d.phase = ready
	}
	if c == '*' && d.fetching != "" {
		return // a message is on its way already
	}
	if d.digits == "" {
		d.say(nil)
		if c == '*' && d.phone != nil && d.link != nil {
			d.later(restAfter)
			d.messages(true) // with a dial tone only after them, or one that hangs up by itself is gone before
			return
		}
	}
	switch {
	case c == '#' && d.digits != "":
		d.dial()
		return
	case c < '0' || c > '9':
		if d.digits == "" {
			d.again()
		}
		return
	case len(d.digits) < 20:
		d.digits += string(c)
	}
	switch {
	case d.emergency(d.digits):
		d.dial()
	case len(d.digits) == 1 && c != '9' && c != '1' && !d.begins(d.digits) && !d.numbers():
		d.later(keyWait)
	default:
		d.later(numberWait)
	}
}

// begins says whether the emergency number of another country than the US begins with these digits.
func (d *desk) begins(digits string) bool {
	return d.phone != nil && strings.HasPrefix(d.phone.EmergencyNumber, digits)
}

// numbers says whether anybody in the crew has an ordinary phone number.
func (d *desk) numbers() bool {
	if d.phone != nil {
		for _, m := range d.phone.Crew {
			if m.Via == "number" {
				return true
			}
		}
	}
	return false
}

func (d *desk) dial() {
	digits := d.digits
	d.digits, d.dialed, d.joined = "", time.Now(), time.Time{}
	d.quiet()
	d.ref = strconv.FormatUint(rand.Uint64(), 36)
	d.phase, d.call, d.lost = trying, "", lost{}
	to, first := &protocol.Target{Digits: digits}, []step(nil)
	if digits == "0" {
		to, first = &protocol.Target{Help: true}, []step{{sound: words("help")}}
	}
	d.say(nil, first...)
	if !d.send(protocol.Up{Type: protocol.Dial, Ref: d.ref, To: to}) {
		why := "no-server"
		if d.emergency(digits) || digits == "112" || digits == "999" {
			why = protocol.WhyEmergency
		}
		d.again(step{sound: words(why)})
	}
}

/* ---------- time passes ---------- */

func (d *desk) up(t *time.Timer) {
	if t != d.timer {
		return
	}
	d.timer = nil
	switch d.phase {
	case ready:
		if d.digits != "" {
			if len(d.digits) == 2 && d.digits[1] == '0' && d.begins(d.digits) {
				d.digits = "0" // the first key was too late to answer, and could have been that of 102
			}
			d.dial()
			return
		}
		if len(d.play) > 0 { // still speaking, for example a long message
			d.later(restAfter)
			return
		}
		d.phase = resting
		hang := step{sound: append(words("hang-up"), media.Hush(2500)...)}
		d.say(nil, hang, hang, hang, step{then: d.letGo})
	case joining, live:
		if !d.online { // no server for a while and no sound either
			d.drop()
			d.again(step{sound: words("lost")})
		}
	}
}

/* ---------- what the server says ---------- */

func (d *desk) hear(ctx context.Context, x any) {
	switch x := x.(type) {
	case heard:
		if x.from == d.link {
			d.server(x.m)
		}
	case linkUp:
		if x.from == d.link {
			d.connected()
		}
	case linkDown:
		if x.from == d.link && d.online {
			d.online = false
			d.log.Warn("lost the server, trying again")
			d.rings = nil
			if d.belled != "" {
				d.belled = ""
				d.line.StopRing()
			}
			if d.phase == trying || (d.phase == joining && !d.talked) {
				was := lost{d.ref, d.call}
				d.drop()
				d.again(step{sound: words("no-server")})
				d.lost = was
			} else if d.broke {
				d.later(joinTries)
			}
		}
	case linkGone:
		if x.from == d.link {
			d.gone(ctx)
		}
	case voice:
		if x.leg == d.leg && d.phase == live {
			d.flow.take(x.p, d.ear)
		}
	case legSays:
		if x.leg == d.leg {
			d.path(x.state)
		}
	case paired:
		d.pairedWith(ctx, x)
	case fetched:
		d.playMessage(x)
	case timeUp:
		d.up(x.t)
	case sayHello:
		d.tries = 0
		d.hello()
	case rungOut:
		if x.ring == d.ring && d.belled != "" && !d.called() {
			d.belled = ""
			d.line.StopRing()
			d.ringNext()
		}
	case onceMore:
		if d.owed && d.phase == down {
			d.hello()
		}
	case waitHere:
		d.waitInHelm(ctx)
	}
}

func (d *desk) connected() {
	d.online = true
	d.log.Info("connected to the server")
	if d.call != "" && d.talked {
		// It may have ended meanwhile. The server answers with Stop, or brings
		// both sides together again.
		d.send(protocol.Up{Type: protocol.Media, Call: d.call, State: "connected"})
	}
	if d.phase == ready && d.loop != nil {
		d.loop = dialTone // whatever is being said now is said to the end
	}
}

func (d *desk) gone(ctx context.Context) {
	d.log.Warn("a captain took this telephone out of the home")
	if err := d.keep(""); err != nil {
		d.log.Error("cannot save", "error", err)
	}
	if d.stop != nil {
		d.stop()
	}
	d.link, d.stop, d.phone, d.online, d.rings = nil, nil, nil, false, nil
	if d.belled != "" {
		d.belled = ""
		d.line.StopRing()
	}
	d.drop()
	d.waitInHelm(ctx)
	if d.phase != down {
		d.quiet()
		d.phase = pairing
		d.say(nil, step{sound: words("out"), then: func() { d.introduce(ctx) }})
	}
}

// found takes a call back that was lost with the server, if somebody still waits for it here and has dialed nothing else.
func (d *desk) found(m protocol.Down) bool {
	if d.phase != ready && d.phase != resting || d.digits != "" || (m.Ref == "" || m.Ref != d.lost.ref) && (m.Call == "" || m.Call != d.lost.call) {
		return false
	}
	d.log.Info("the call is back")
	d.quiet()
	d.phase, d.ref, d.call, d.lost = trying, d.lost.ref, m.Call, lost{}
	d.say(nil)
	return true
}

func (d *desk) server(m protocol.Down) {
	switch m.Type {
	case protocol.PhoneIs:
		if d.phone == nil && m.Phone != nil {
			d.log.Info("this is " + m.Phone.You.Name + "’s telephone")
		}
		d.phone = m.Phone
		if l, ok := d.line.(interface{ Emergency(number string) }); ok && m.Phone != nil {
			l.Emergency(m.Phone.EmergencyNumber) // there a key that answers can be the first of it
		}
	case protocol.Ring:
		d.ringFor(m)
	case protocol.Bell:
		if m.Why == "" && d.phase == down && len(d.rings) == 0 && d.belled == "" {
			d.ringAhoy(supper, bellFor)
		}
	case protocol.Calling:
		if !d.found(m) && (m.Ref != "" && (m.Ref != d.ref || d.phase != trying) || m.Ref == "" && m.Call != d.call) {
			d.send(protocol.Up{Type: protocol.HangUp, Call: m.Call}) // the handset is down again already
			break
		}
		d.call = m.Call
		switch {
		case d.phase == trying && m.State == "trying" && m.Peer != nil && m.Peer.Via == "number" && m.Peer.Contact != "":
			// Flush any queued app ringback when the same call changes route.
			d.say(tryingLine)
		case d.phase == trying && m.State == "ringing":
			if d.loop != nil {
				d.line.Flush()
			}
			d.loop = ringback
			d.sound()
		}
		d.alone()
	case protocol.Refused:
		if m.Ref == d.ref && d.phase == trying {
			d.sorry(m)
		}
	case protocol.Error:
		if m.Ref == d.ref && d.phase == trying {
			d.sorry(protocol.Down{Why: "sorry"})
		}
	case protocol.Join:
		d.join(m)
	case protocol.Signal:
		if m.Call == d.call && d.leg != nil {
			if err := d.leg.Signal(m.Signal); err != nil {
				d.log.Warn("could not use what the other phone sent", "error", err)
			}
		}
	case protocol.Live:
		if m.Call == d.call && d.leg != nil {
			d.talked = true
			d.talk()
		}
	case protocol.Warn:
		if m.Call == d.call {
			d.over = append(append([]byte(nil), chime...), words("minute")...)
		}
	case protocol.Sound:
		if m.Call == d.call {
			d.over = append([]byte(nil), voices.Fun(m.Sound)...)
		}
	case protocol.Stop:
		d.stopped(m)
	}
}

/* ---------- somebody calls ---------- */

func (d *desk) ringFor(m protocol.Down) {
	if m.Peer == nil || d.link == nil {
		return
	}
	d.rings = append(d.rings, ringing{m.Call, *m.Peer})
	switch d.phase {
	case down:
		if d.belled == supper {
			d.belled = ""
			d.line.StopRing()
		}
		d.ringNext()
	case live:
		d.over = append([]byte(nil), knock...)
	case ready, resting:
		if d.digits == "" { // the bell starts when the handset goes down
			d.say(d.loop, step{sound: append(append([]byte(nil), knock...), media.Hush(1500)...)}, step{sound: words("hang-up")})
		}
	}
}

// ringAhoy rings for a while without a call.
func (d *desk) ringAhoy(what string, long time.Duration) {
	d.belled = what
	d.line.Ring(line.Caller{Name: "Ahoy", Pattern: 5})
	d.ringUntil(long)
}

// ringUntil sets when that ends.
func (d *desk) ringUntil(long time.Duration) {
	d.ring++ // what was set before doesn't count any more
	ring := d.ring
	time.AfterFunc(long, func() {
		select {
		case d.news <- rungOut{ring}:
		case <-d.b.done:
		}
	})
}

func (d *desk) ringNext() {
	if d.phase != down || d.belled != "" || len(d.rings) == 0 {
		return
	}
	r := d.rings[0]
	d.belled = r.call
	number := r.peer.Number
	for _, m := range d.crew() {
		if m.ID == r.peer.Contact && number == "" && m.Key > 0 {
			number = strconv.Itoa(m.Key) // the key that calls them back
		}
	}
	d.line.Ring(line.Caller{Name: r.peer.Name, Number: digitsOf(number), Pattern: r.peer.Ring})
}

func (d *desk) crew() []protocol.Mate {
	if d.phone == nil {
		return nil
	}
	return d.phone.Crew
}

func digitsOf(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
}

func (d *desk) stopped(m protocol.Down) {
	for i, r := range d.rings {
		if r.call == m.Call {
			d.rings = append(d.rings[:i:i], d.rings[i+1:]...)
			break
		}
	}
	if d.belled != "" && d.belled == m.Call {
		d.belled = ""
		d.line.StopRing()
		d.ringNext()
		return
	}
	if m.Call != d.call || d.call == "" {
		return
	}
	d.drop()
	d.sorry(m)
}

// sorry says why there is no call, and lets somebody dial again or leave a
// message.
func (d *desk) sorry(m protocol.Down) {
	first := step{sound: d.why(m)}
	if _, open := d.line.(line.Handsfree); m.Message > 0 && d.online && !open {
		d.phase, d.call, d.ref = recording, "", ""
		d.quiet()
		d.rec = nil
		d.say(nil, first, step{sound: append(words("leave"), beep...), then: func() {
			d.rec = make([]byte, 0, 10*media.Rate)
		}})
		return
	}
	d.again(first)
	d.later(restSooner)
}

// why finds the sentence. Names can't be spoken here, so it says "they".
func (d *desk) why(m protocol.Down) []byte {
	now := time.Now()
	if d.phone != nil {
		if z, err := time.LoadLocation(d.phone.TZ); err == nil {
			now = now.In(z)
		}
	}
	until := func() []byte {
		if m.Until == nil {
			return words("later")
		}
		return untilWords(m.Until.In(now.Location()), now)
	}
	switch m.Why {
	case protocol.WhyHungUp:
		return bye
	case string(rules.Hushed):
		return append(words("hushed"), until()...)
	case string(rules.ClosedHour):
		name := "closed"
		if d.phone != nil {
			switch d.phone.Now.Mode {
			case rules.School:
				name = "school"
			case rules.Quiet:
				name = "quiet"
			case rules.Bed:
				name = "bed"
			}
		}
		return append(words(name), until()...)
	case protocol.WhyEmergency:
		return append(append(words(m.Why), media.Hush(300)...), words(m.Why)...)
	case protocol.WhyElsewhere:
		return nil
	}
	if b := words(m.Why); len(b) > media.Rate/4 {
		return b
	}
	return words("sorry")
}

/* ---------- talking ---------- */

func (d *desk) join(m protocol.Down) {
	if (m.Call != d.call || d.call == "") && !d.found(m) {
		d.send(protocol.Up{Type: protocol.HangUp, Call: m.Call}) // it was over here already, while the server was away
		return
	}
	if d.leg != nil {
		d.leg.Close()
	}
	d.quiet()
	d.flow = flow{}
	call, link := d.call, d.link
	var leg *media.Leg
	made := make(chan struct{})
	tell := func(x func() any) {
		<-made
		select {
		case d.news <- x():
		case <-d.b.done:
		}
	}
	if d.b.cfg.ICE != nil {
		m.ICE = d.b.cfg.ICE("bridge")
	}
	l, err := d.b.eng.Join(m, media.Hooks{
		Signal: func(s protocol.SignalData) { link.send(protocol.Up{Type: protocol.Signal, Call: call, Signal: &s}) },
		Sound: func(p *rtp.Packet) {
			<-made
			select {
			case d.news <- voice{leg, p}:
			default: // a busy moment: a hole in the voice is better than a delay
			}
		},
		State: func(s string) { go tell(func() any { return legSays{leg, s} }) },
	})
	leg = l
	close(made)
	d.leg = l
	if err != nil {
		d.log.Error("cannot start the sound of a call", "error", err)
		d.leg = nil
		d.send(protocol.Up{Type: protocol.Media, Call: d.call, State: "failed", Round: m.Round})
		return
	}
	if !d.talked {
		d.phase = joining
		d.say(nil)
	}
}

func (d *desk) path(state string) {
	switch state {
	case "connected":
		d.broke = false
		d.send(protocol.Up{Type: protocol.Media, Call: d.call, State: "connected"})
		if d.talked { // back after a break: the server says no second "live"
			d.talk()
		}
	case "failed":
		d.broke = true
		if !d.send(protocol.Up{Type: protocol.Media, Call: d.call, State: "failed", Round: d.leg.Round()}) {
			d.later(joinTries)
		}
	}
}

func (d *desk) talk() {
	if d.phase != live {
		d.phase, d.play, d.loop = live, nil, nil
		d.line.Flush()
		d.quiet()
	}
}

// ear passes one frame of the far voice to the handset.
func (d *desk) ear(f []byte) {
	if len(d.over) > 0 {
		n := min(len(d.over), len(f))
		f = media.Mix(f, d.over[:n])
		d.over = d.over[n:]
	}
	d.line.Talk(f)
}

// mouth takes one frame from the handset.
func (d *desk) mouth(f []byte) {
	switch d.phase {
	case live:
		if d.leg != nil {
			_ = d.leg.Out.Frame(f)
		}
	case recording:
		if d.rec == nil {
			return // the beep has not come yet
		}
		if d.rec = append(d.rec, f...); len(d.rec) >= longest {
			d.finishMessage()
			d.again(step{sound: beep})
		}
	}
}

/* ---------- messages ---------- */

func (d *desk) finishMessage() {
	rec := d.rec
	d.rec = nil
	if d.phase != recording || len(rec) < shortest+clickOff || d.link == nil {
		return
	}
	key, file := d.link.key, wavFile(rec[:len(rec)-clickOff])
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := d.api.call(ctx, "POST", "messages", key, file, nil); err != nil {
			d.log.Warn("could not leave the message", "error", err)
		}
	}()
}

// messages plays what somebody left: what is new, or with all everything.
func (d *desk) messages(all bool) {
	if d.phone == nil || d.link == nil {
		return
	}
	for _, m := range d.phone.Messages {
		if d.played[m.ID] || (m.Heard && !all) {
			continue
		}
		again := len(d.played) > 0
		d.played[m.ID] = true
		id, key := m.ID, d.link.key
		d.fetching = id
		word := "message"
		if again {
			word = "next"
		}
		d.say(nil, step{sound: words(word)})
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			var b []byte
			if err := d.api.call(ctx, "GET", "messages/"+id+"/sound", key, nil, &b); err != nil {
				d.log.Warn("could not get a message", "error", err)
			}
			select {
			case d.news <- fetched{id, fromWAV(b)}:
			case <-d.b.done:
			}
		}()
		return
	}
	if all || len(d.played) > 0 {
		d.again()
	}
}

func (d *desk) playMessage(x fetched) {
	if x.id != d.fetching {
		return // somebody has hung up since
	}
	d.fetching = ""
	if d.phase != ready || d.digits != "" || d.link == nil {
		return
	}
	if len(x.sound) == 0 {
		d.again()
		return
	}
	key := d.link.key
	d.play = append(d.play, step{sound: append(x.sound, media.Hush(700)...), then: func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := d.api.call(ctx, "POST", "messages/"+x.id+"/heard", key, struct{}{}, nil); err != nil {
				d.log.Warn("could not mark a message", "error", err)
			}
		}()
		d.messages(false)
	}})
}

/* ---------- a new box ---------- */

func (d *desk) welcome() *Welcome {
	if d.b.cfg.Welcome == nil {
		return nil
	}
	return d.b.cfg.Welcome()
}

// greetWith rings, so that somebody lifts the handset and hears where to go on.
func (d *desk) greetWith(at *Welcome) {
	if w := d.wifi(); w == WifiWait || w == WifiLost {
		return // there will be more to say
	}
	if at != nil && d.link == nil && d.phase == down && d.belled == "" {
		d.ringAhoy(hello, helloFor)
	}
}

// hello has news for whoever is there.
func (d *desk) hello() {
	at, wifi := d.welcome(), d.wifi()
	isNew := d.link == nil && at != nil
	d.owed = false
	switch {
	case isNew && d.phase == greeting:
		d.greet(at)
	case !isNew && wifi == "":
	case d.belled == hello || d.belled == tide:
		d.ringUntil(helloFor) // it rings already, for older news
	case d.phase != down || d.belled != "":
		d.owed = wifi != WifiJoin // when the handset goes down. But whoever has pressed the pound key has heard that
	case isNew:
		d.greetWith(at)
	default:
		d.ringAhoy(tide, helloFor)
	}
}

// greet says that the telephone works, and where a grown-up does the rest.
func (d *desk) greet(at *Welcome) {
	d.phase = greeting
	first, where := words("hello"), []byte(nil)
	switch wifi := d.wifi(); wifi {
	case "":
	case WifiOn:
		first = words("wifi-on", "wifi-you-too")
	default:
		about := d.about(wifi)
		first = about
		if wifi == WifiJoin || wifi == WifiWait {
			first = append(words("works"), about...)
		}
		again, last := step{sound: append(media.Hush(2500), about...)}, step{then: d.toTheTable}
		if wifi == WifiLost {
			last.sound = words("hang-up")
		}
		d.say(offHook, step{sound: first}, again, again, last)
		return
	}
	if at.Named {
		where = append(append(where, words("go-to")...), media.Hush(700)...)
		if at.Addr.IsValid() {
			where = append(where, words("or-numbers")...)
		}
	} else {
		where = append(where, words("go-to-numbers")...)
	}
	if at.Addr.IsValid() {
		where = append(where, addressWords(at.Addr)...)
		if at.Named && d.mayOpen() {
			where = append(append(where, media.Hush(500)...), words("wifi-other")...)
		}
	}
	again := step{sound: slices.Concat(media.Hush(1500), words("again"), where)}
	d.say(offHook, step{sound: append(first, where...)}, again, again, step{sound: words("hang-up")}, step{then: d.toTheTable})
}

// toTheTable lets go of a handset that has heard everything. If there was news, most likely nobody was at the other end:
// people lay it on the table while they type the password. So the telephone rings once more when it is back in its place.
func (d *desk) toTheTable() {
	switch d.wifi() {
	case WifiOn, WifiPassword, WifiAway, WifiNo:
		d.owed, d.tries = true, 0
	}
	d.letGo()
}

/* ---------- the home Wi-Fi ---------- */

var aboutWifi = map[Wifi][]string{
	WifiWait:     {"wifi-wait", "wifi-news"},
	WifiJoin:     {"wifi-join", "wifi-tap", "or-numbers"}, // about reads out the numbers
	WifiPassword: {"wifi-password", "wifi-again", "wifi-news"},
	WifiAway:     {"wifi-away", "wifi-again", "wifi-news"},
	WifiNo:       {"wifi-no", "wifi-again", "wifi-news"},
	WifiOn:       {"wifi-on"},
	WifiLost:     {"wifi-lost"},
}

func (d *desk) about(w Wifi) []byte {
	if w != WifiJoin {
		return words(aboutWifi[w]...)
	}
	return slices.Concat(words(aboutWifi[w]...), addressWords(d.b.cfg.Ashore), media.Hush(500), words("wifi-news"))
}

func (d *desk) wifi() Wifi {
	if d.b.cfg.Wifi == nil {
		return ""
	}
	return d.b.cfg.Wifi()
}

func (d *desk) mayOpen() bool { return d.b.cfg.MayOpen != nil && d.b.cfg.MayOpen(d.online) }

// openWifi is the pound key while the home Wi-Fi is no good. Only somebody at the telephone can press it: the box's own
// Wi-Fi has no password, so it doesn't open by itself in a home that is set up.
func (d *desk) openWifi() bool {
	if !d.mayOpen() || d.phase != ready && d.phase != resting && d.phase != greeting && d.phase != pairing {
		return false
	}
	d.b.cfg.OpenWifi()
	if d.phase == resting {
		d.phase = ready
	}
	if d.phase == ready {
		d.later(restAfter)
	}
	about := d.about(WifiJoin)
	d.say(d.loop, step{sound: about}, step{sound: append(media.Hush(2500), about...)})
	return true
}

/* ---------- a new telephone ---------- */

// waitInHelm tells the server of our own box about this telephone, so that a
// captain finds it in the Helm.
func (d *desk) waitInHelm(ctx context.Context) {
	if d.b.cfg.Secret != "" && d.link == nil && d.pair == nil {
		d.askCode(ctx)
	}
}

// introduce reads out six numbers until a captain has typed them in the Helm.
// The wait goes on when the handset is down.
func (d *desk) introduce(ctx context.Context) {
	if d.code != "" {
		d.readCode()
		return
	}
	d.say(nil)
	if d.pair == nil {
		d.askCode(ctx)
	}
}

func (d *desk) askCode(ctx context.Context) {
	ctx, d.pair = context.WithCancel(ctx)
	go func() {
		tell := func(p paired) {
			select {
			case d.news <- p:
			case <-ctx.Done():
			}
		}
		var p struct{ ID, Code, Secret, Key string }
		about := map[string]string{"name": d.b.name(d.line.ID()), "kind": "bridge", "app": d.b.cfg.App}
		if own, ok := d.line.(line.Keyed); ok {
			about["key"], _ = own.Key()
			about["name"] = cmp.Or(own.Name(), about["name"])
		}
		if err := d.api.call(ctx, "POST", "pair", "", about, &p); err != nil {
			tell(paired{err: err})
			return
		}
		if p.Key != "" { // a captain has added it already
			tell(paired{key: p.Key})
			return
		}
		tell(paired{code: p.Code})
		for fails := 0; ; {
			var got struct{ State, Key string }
			err := d.api.call(ctx, "POST", "pair/"+p.ID+"/wait", "", map[string]string{"secret": p.Secret}, &got)
			switch {
			case errors.Is(err, errDeclined) || errors.Is(err, errExpired):
				tell(paired{err: err})
				return
			case err != nil:
				if fails++; fails > 20 || ctx.Err() != nil {
					tell(paired{err: err})
					return
				}
				select {
				case <-time.After(3 * time.Second):
				case <-ctx.Done():
					return
				}
			case got.Key != "":
				tell(paired{key: got.Key})
				return
			default:
				fails = 0
			}
		}
	}()
}

// isNew writes about a new telephone into the log. A line.Keyed may come from the internet, and nobody there should be
// able to fill the log, so those are only for a closer look.
func (d *desk) isNew(ctx context.Context, level slog.Level, what string, more ...any) {
	if _, anybody := d.line.(line.Keyed); anybody {
		level = slog.LevelDebug
	}
	d.log.Log(ctx, level, what, more...)
}

func (d *desk) readCode() {
	if d.b.cfg.Secret != "" { // it is in the Helm already
		again := step{sound: append(media.Hush(4000), words("whose")...)}
		d.say(offHook, step{sound: words("whose")}, again, again, step{sound: words("hang-up")}, step{then: d.letGo})
		return
	}
	numbers := codeWords(d.code)
	round := step{sound: append(append(media.Hush(900), words("again")...), numbers...)}
	d.say(media.Hush(1000), step{sound: append(words("new"), numbers...)}, round, round, round, round, round)
}

func (d *desk) pairedWith(ctx context.Context, p paired) {
	if p.code != "" {
		d.code = p.code
		if d.b.cfg.Secret == "" {
			d.isNew(ctx, slog.LevelInfo, "to add this telephone, type these numbers in the Helm", "numbers", p.code[:3]+" "+p.code[3:])
		}
		if d.phase == pairing {
			d.readCode()
		}
		return
	}
	if d.pair != nil {
		d.pair()
		d.pair = nil
	}
	d.code = ""
	switch {
	case p.key != "":
		if err := d.keep(p.key); err != nil {
			d.log.Error("cannot save the key of this telephone; it will be new again after a restart", "error", err)
		}
		d.connect(ctx, p.key)
		d.log.Info("this telephone is part of the home now")
		switch {
		case d.phase == pairing || d.phase == greeting:
			d.online = true // it is about to be: the dial tone should sound right
			done := "paired"
			if d.bare() {
				done = "paired-button"
			}
			d.again(step{sound: words(done)})
		case d.belled == hello:
			d.belled = ""
			d.line.StopRing()
		}
	case d.b.cfg.Secret != "" && !errors.Is(p.err, errDeclined):
		if d.phase == pairing && !errors.Is(p.err, errExpired) {
			d.say(offHook, step{sound: words("no-server")})
		}
		time.AfterFunc(askAgain, func() {
			select {
			case d.news <- waitHere{}:
			case <-d.b.done:
			}
		})
	case d.phase != pairing: // a new code comes when somebody lifts the handset
	case errors.Is(p.err, errDeclined):
		d.say(offHook, step{sound: words("pair-no")})
	case errors.Is(p.err, errExpired):
		d.introduce(ctx)
	default:
		d.isNew(ctx, slog.LevelWarn, "cannot reach the server", "error", p.err)
		d.say(offHook, step{sound: words("no-server")})
	}
}
