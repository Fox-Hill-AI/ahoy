package protocol

import (
	"time"

	"github.com/Fox-Hill-AI/ahoy/rules"
)

// Helm is everything a captain can see and steer: their own home, and nothing
// of any other.
type Helm struct {
	Home    Home         `json:"home"`
	People  []Person     `json:"people"`
	Live    []LiveCall   `json:"live"`
	Log     []LogEntry   `json:"log"`
	Invites []Invite     `json:"invites"`
	Lines   []Line       `json:"lines"`
	Server  ServerStatus `json:"server"`
	// More is true when the log goes further back than this.
	More bool `json:"more,omitempty"`
	// Waiting are old telephones at the box that nobody has given to somebody yet,
	// for the home that owns the box only.
	Waiting []NewPhone `json:"waiting,omitempty"`
}

// NewPhone is a telephone that is plugged in and waits for a captain.
type NewPhone struct {
	Code string `json:"code"` // what pair/decide wants
	Name string `json:"name"`
}

// Home is one family.
type Home struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	TZ   string `json:"tz"`
	// KeepLog and KeepMessages are days before the call log and messages are
	// deleted. 0 keeps nothing.
	KeepLog      int `json:"keepLog"`
	KeepMessages int `json:"keepMessages"`
	// Code is true when four digits open the Helm.
	Code bool `json:"code,omitempty"`
}

// Person has a phone in this home.
type Person struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Flag    Flag   `json:"flag"`
	Grown   bool   `json:"grown"`
	Captain bool   `json:"captain"` // may use the Helm
	// Above is a captain who was here before the one asking. Only they, or a
	// captain from before them, can take them off the Helm.
	Above bool `json:"above,omitempty"`
	// Chose is false until they have picked their flag themselves.
	Chose bool `json:"chose,omitempty"`
	// Rules, AlsoRing, TakesMessages and Look matter mostly for children.
	Rules         rules.Rules `json:"rules"`
	AlsoRing      bool        `json:"alsoRing"` // ring the captains' phones too
	TakesMessages bool        `json:"takesMessages"`
	// PrivateMessages keeps their messages to themselves: no captain can play them.
	PrivateMessages bool              `json:"privateMessages"`
	Look            map[string]string `json:"look"`
	Now             Now               `json:"now"`
	Crew            []Contact         `json:"crew"`
	Devices         []Device          `json:"devices"`
	Messages        []Message         `json:"messages"`
	Asks            []Ask             `json:"asks"`
	// Today is the plan that counts today, with the coming night.
	Today    []Slot `json:"today"`
	School   bool   `json:"school"`   // today
	Tomorrow bool   `json:"tomorrow"` // school tomorrow
	// Friends are the minutes with friends on each of the last seven days, today last.
	Friends []int `json:"friends"`
}

// Contact is one person in somebody's crew, with the switches a captain sets.
type Contact struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Flag   Flag   `json:"flag"`
	Grown  bool   `json:"grown"`
	Via    string `json:"via"`
	Number string `json:"number,omitempty"`
	// Person identifies a member of this home, even with a different crew name.
	Person   string    `json:"person,omitempty"`
	Line     string    `json:"line,omitempty"`
	Fallback *Fallback `json:"fallback,omitempty"`
	// Home is set when they belong to another family on this server.
	Home   string `json:"home,omitempty"`
	In     bool   `json:"in"`
	Out    bool   `json:"out"`
	Always bool   `json:"always"`
	Max    int    `json:"max"`              // longest call in minutes, 0 for no limit
	Break  bool   `json:"break,omitempty"`  // the kid is taking a break from them
	Family bool   `json:"family,omitempty"` // a sister or brother: no friend minutes
	// Waiting is true when the other family's yes is missing. Digits are set while
	// it has not come yet: both families see the same four.
	Waiting bool   `json:"waiting,omitempty"`
	Digits  string `json:"digits,omitempty"`
	Can     bool   `json:"can"` // may ring in right now
	Why     string `json:"why,omitempty"`
}

// Fallback is set only in the Helm. The regular phone never needs the digits.
type Fallback struct {
	Number   string `json:"number"`
	Line     string `json:"line"`
	Incoming bool   `json:"incoming"`
	Ready    bool   `json:"ready"`
}

// Device is one paired phone, browser or box.
type Device struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Kind     string    `json:"kind"` // "app" or "bridge"
	App      string    `json:"app,omitempty"`
	NoKeys   bool      `json:"noKeys,omitempty"` // can't dial numbers, not even 911
	Online   bool      `json:"online"`
	Push     bool      `json:"push"` // rings while closed
	LastSeen time.Time `json:"lastSeen"`
	This     bool      `json:"this,omitempty"` // the one asking
}

// LiveCall is a call happening now.
type LiveCall struct {
	ID      string    `json:"id"`
	Person  string    `json:"person"` // id of the person in this home
	Peer    Peer      `json:"peer"`
	Out     bool      `json:"out"`
	State   string    `json:"state"` // "trying", "ringing" or "live"
	Started time.Time `json:"started"`
	Ends    time.Time `json:"ends,omitzero"`
}

// LogEntry is one line of the call log.
type LogEntry struct {
	ID      string       `json:"id"`
	Person  string       `json:"person"`
	Peer    Peer         `json:"peer"`
	Out     bool         `json:"out"`
	At      time.Time    `json:"at"`
	Seconds int          `json:"seconds"` // 0 when nobody talked
	Why     string       `json:"why"`
	Dial    *DialAttempt `json:"dial,omitempty"` // only for the caller's captain
}

// DialAttempt describes the phone-line part of one outgoing call. Keep the
// destination and the provider's free-form response out of this report.
type DialAttempt struct {
	Backup   bool `json:"backup,omitempty"`
	Skipped  bool `json:"skipped,omitempty"`  // the call ended without trying its backup
	After    int  `json:"after,omitempty"`    // seconds spent trying Ahoy first
	Wait     int  `json:"wait"`               // seconds on the line before answer or stop
	Progress int  `json:"progress,omitempty"` // 180 (ringing) or 183 (progress only)
	LineReply
}

// LineReply is either a SIP status received from the provider or a short
// local failure category. A sign-in can succeed while a call still fails.
type LineReply struct {
	Code    int    `json:"code,omitempty"`
	Problem string `json:"problem,omitempty"` // offline, auth, timeout, audio or connection
}

// Invite is a link that was sent and not used yet.
type Invite struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"` // "friend", "guest", "captain" or "device"
	For     string    `json:"for,omitempty"`
	Name    string    `json:"name"`
	Always  bool      `json:"always,omitempty"` // they get through at any hour
	Expires time.Time `json:"expires"`
}

// Change is something a captain did at the Helm: "Dad", "changed Mia’s hours".
type Change struct {
	Who string    `json:"who"`
	Say string    `json:"say"`
	At  time.Time `json:"at"`
}

// Line connects Ahoy to another calling platform or a calling service over SIP.
// The password can be set but never read back.
type Line struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Server    string `json:"server"`    // host or host:port
	Transport string `json:"transport"` // "udp", "tcp" or "tls"
	User      string `json:"user"`
	AuthUser  string `json:"authUser,omitempty"`
	CallerID  string `json:"callerId,omitempty"`
	Country   string `json:"country,omitempty"` // for numbers dialed without one, e.g. "1"
	// Prefix is dialed before every full number, such as "9", or "+" for Twilio.
	Prefix string `json:"prefix,omitempty"`
	// Register signs in like a phone. Off for providers that know the server's address.
	Register bool `json:"register"`
	// Rings lists the people who ring when a call comes in on this line.
	Rings []string `json:"rings"`
	// Emergency is true once a captain has confirmed the address and the test call.
	Emergency bool   `json:"emergency"`
	Address   string `json:"address,omitempty"`
	// Number is what people call to reach this line, as a captain has typed it.
	Number string `json:"number,omitempty"`
	// Tested is when somebody last heard the test line of 911 over this line.
	Tested *time.Time `json:"tested,omitempty"`
	// Confirmed is when a captain last said that 911 gets the right address. It
	// is empty after the address or the account has changed.
	Confirmed *time.Time `json:"confirmed,omitempty"`
	// TestNumber is the test line for 911 at this calling service. Empty means 933.
	TestNumber string `json:"testNumber,omitempty"`
	State      string `json:"state"` // "ready", "connecting" or "error"
	Problem    string `json:"problem,omitempty"`
}

// ServerStatus helps a captain see that everything works.
type ServerStatus struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Secure  bool   `json:"secure"` // reached over HTTPS, which browsers need for the microphone
	Relay   bool   `json:"relay"`  // can carry calls that cannot connect directly
	// Owner is true for the home that set up this server. Only that home can
	// connect phone lines, because a line opens connections from its network.
	Owner bool `json:"owner"`
	// Box is true when the server runs on a box that old telephones plug into.
	Box bool `json:"box,omitempty"`
	// Copied is when somebody last saved a copy of everything, for the owner only.
	Copied *time.Time `json:"copied,omitempty"`
	// Restored is the day this server went back to with an old copy, until a captain has looked over what came back
	// with it, for the owner only.
	Restored *time.Time `json:"restored,omitempty"`
	// Full is true when the disk is so full that nobody can leave messages, for the owner only.
	Full bool `json:"full,omitempty"`
	// Others are the other families on this server, for the owner only.
	Others []Neighbor `json:"others,omitempty"`
	// Update is about newer versions of Ahoy, for the owner only. It is missing where Ahoy can't update itself.
	Update *Update `json:"update,omitempty"`
}

// Update is what a captain sees of a newer Ahoy.
type Update struct {
	// State is empty while nothing goes on, or "looking", "coming" (it is on its way, see Percent), "waiting" (until
	// nobody is on the phone), "starting", "trying" while a new version still has to show that it runs well, or
	// "returning" when the version from before starts as soon as nobody is on the phone.
	State   string `json:"state,omitempty"`
	Percent int    `json:"percent,omitempty"`
	// Off is true when nobody has told this Ahoy where to look for newer versions.
	Off bool `json:"off,omitempty"`
	// New is a version that can be had, or the one that State is about, and Notes say what is new in it.
	New   string `json:"new,omitempty"`
	Notes string `json:"notes,omitempty"`
	// Looked is when Ahoy last asked and got an answer.
	Looked *time.Time `json:"looked,omitempty"`
	// Files is true when a captain may send a program of their own: a test build. Test is true while one is running.
	Files bool `json:"files,omitempty"`
	Test  bool `json:"test,omitempty"`
	// Problem says in plain words why the last try to look or to bring it here didn't work.
	Problem string `json:"problem,omitempty"`
	// Back is a version that didn't run well here, so that the one from before is back. It stays until a captain has
	// seen it.
	Back string `json:"back,omitempty"`
	// Passed is a newer version that was given up here, also when a captain wanted to go back. The box doesn't get it
	// again, only the next one.
	Passed string `json:"passed,omitempty"`
}

// Neighbor is another family on the same server.
type Neighbor struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	People int    `json:"people"`
}
