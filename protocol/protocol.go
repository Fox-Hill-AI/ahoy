// Package protocol holds the messages an Ahoy phone and an Ahoy server send
// each other. The same types serve the web app, the bridge and the server.
//
// A phone opens one WebSocket to /api/v1/phone and keeps it open. Every message
// is one JSON object with a "type". Unknown types and fields must be ignored,
// so that old phones keep working with a newer server.
//
// Sound never passes through here. Once a call is answered, the two phones
// exchange "signal" messages and then talk to each other directly over WebRTC.
package protocol

import (
	"encoding/json"
	"time"

	"github.com/Fox-Hill-AI/ahoy/rules"
)

// Version of the protocol. It changes only when an old phone would break.
const Version = 1

// Messages a phone sends.
const (
	// Hello comes first, again after every reconnect, and whenever NoKeys has changed. App, Tab, NoKeys.
	Hello = "hello"
	// Dial starts a call. To, and Ref to match the answer. The server replies
	// with Calling or Refused.
	Dial = "dial"
	// Answer picks up a ringing call. Call.
	Answer = "answer"
	// HangUp ends a call, declines one that rings, or gives up dialing. Call.
	HangUp = "hangup"
	// Signal carries WebRTC setup to the other phone. Call, Signal. Goes both ways.
	Signal = "signal"
	// Media reports that the sound connected or failed. Call, State.
	Media = "media"
	// Sound plays a fun sound on both phones. Call, Sound. Goes both ways.
	Sound = "sound"
	// Watch asks for Helm messages. Only a captain's phone gets them.
	Watch = "watch"
	// Ping keeps a sleepy network awake. The server answers with Pong.
	Ping = "ping"
)

// Messages a server sends.
const (
	// PhoneIs describes this phone: whom it can call and what it looks like. It
	// replaces everything the phone knew before. Phone.
	PhoneIs = "phone"
	// HelmIs is everything a captain can see and change. Helm.
	HelmIs = "helm"
	// Calling says the call exists. Ref, Call, Peer, State "trying" or "ringing". It comes again after the Hello of a phone
	// that was away meanwhile. A phone that doesn't want the call any more answers with HangUp.
	Calling = "calling"
	// Refused says the call may not happen. Ref, Why, Say, Until.
	Refused = "refused"
	// Ring asks this phone to ring. Call, Peer, For when it is someone else's call.
	Ring = "ring"
	// Join tells both phones to connect. Call, Peer, Offer, ICE, Limit, and Ref for the one that dialed.
	Join = "join"
	// Live says both phones hear each other and the clock runs. Call, Limit.
	Live = "live"
	// Warn says the call ends soon. Call, Limit is what is left, and Say when a
	// captain asked them to say goodbye.
	Warn = "warn"
	// Stop ends the ringing or the call. Call, Why, Say, Message.
	Stop = "stop"
	// Bell is a word from the captains. Say, and Why: nothing for the supper bell,
	// "alert" for something they must know now, "ask" when a kid asks them for
	// something, "yes" or "no" for their answer, "news" when a captain changed
	// something for this phone.
	Bell = "bell"
	// Unpaired says this phone was removed. It must forget its key.
	Unpaired = "unpaired"
	// Pong answers Ping.
	Pong = "pong"
	// Error reports a message the server could not use. Ref, Say.
	Error = "error"
)

// Why a call stopped or was refused. The words from package rules are used too.
const (
	WhyHungUp    = "hung-up"            // the other side hung up
	WhyDeclined  = "declined"           // the other side said not now
	WhyNoAnswer  = "no-answer"          // it rang and nobody came
	WhyBusy      = "busy"               // the other side is on another call
	WhyOffline   = "offline"            // none of their phones is switched on
	WhyElsewhere = "answered-elsewhere" // another phone picked up
	WhyTimeUp    = "time-up"            // the longest call, or bedtime
	WhyLost      = "lost"               // the connection broke
	WhyFailed    = "failed"             // the sound could not connect
	WhyNoLine    = "no-line"            // no connection to ordinary phones
	WhyNumber    = "no-such-number"     // the other phone system doesn't know it
	WhyEmergency = "no-emergency"       // this phone cannot call for help
	WhyCaptain   = "ended-by-captain"   // a grown-up ended it from the Helm
	WhyRemoved   = "removed"            // taken out of the crew during the call
	WhyTheirRest = "their-hours"        // the other phone is resting; no details across families
)

// Up is a message from a phone.
type Up struct {
	Type string `json:"type"`
	// Ref is chosen by the phone and comes back in the reply.
	Ref  string `json:"ref,omitempty"`
	Call string `json:"call,omitempty"`
	// App names the program and its version, for the Helm's list of phones.
	App string `json:"app,omitempty"`
	// NoKeys means that this phone can't dial numbers, not even 911.
	NoKeys bool `json:"noKeys,omitempty"`
	// Tab is a random word that stays the same while the program runs. A phone
	// that reconnects with the same one gets its running call back.
	Tab    string      `json:"tab,omitempty"`
	To     *Target     `json:"to,omitempty"`
	Signal *SignalData `json:"signal,omitempty"`
	// State belongs to Media: "ringing", "connected" or "failed". Before a call is
	// answered, "failed" and "busy" mean that this phone can't ring for it, and
	// "away" means that whoever is calling may have gone, so nothing may cost money.
	State string `json:"state,omitempty"`
	// Only the in-process phone line can report a provider response.
	LineReply LineReply `json:"-"`
	Round     int       `json:"round,omitempty"` // for Media "failed", from the Join it belongs to
	Sound     string    `json:"sound,omitempty"`
}

// Target is whom to call. Exactly one of Contact, Digits and Help is set.
type Target struct {
	// Contact is an id from the phone's crew.
	Contact string `json:"contact,omitempty"`
	// Digits is what somebody dialed: a number, or 1 to 9 for that crew key.
	// 933 is the test line of 911: a voice reads out the address that 911 gets.
	Digits string `json:"digits,omitempty"`
	// Line says which line the call to 933 tests, for a home with several.
	Line string `json:"line,omitempty"`
	// Help rings every grown-up of the home at once. No rule can stop it.
	Help bool `json:"help,omitempty"`
}

// SignalData is WebRTC setup. Exactly one of the two is set.
type SignalData struct {
	// SDP with its Kind, "offer" or "answer".
	Kind string `json:"kind,omitempty"`
	SDP  string `json:"sdp,omitempty"`
	// ICE is one candidate, as the browser made it. An empty object means no more come.
	ICE json.RawMessage `json:"ice,omitempty"`
	// Round is the number from the Join this belongs to. A phone that joins
	// again starts a new round, and leftovers of the old one are dropped.
	Round int `json:"round,omitempty"`
}

// Down is a message from the server.
type Down struct {
	Type  string `json:"type"`
	Ref   string `json:"ref,omitempty"`
	Call  string `json:"call,omitempty"`
	Peer  *Peer  `json:"peer,omitempty"`
	For   *Peer  `json:"for,omitempty"`
	State string `json:"state,omitempty"`

	Why string `json:"why,omitempty"`
	// Say is the sentence to show or speak. It is always kind and always true.
	Say   string     `json:"say,omitempty"`
	Until *time.Time `json:"until,omitempty"`
	// Message says the caller may leave a message of this many seconds.
	Message int `json:"message,omitempty"`

	// Offer is true for the phone that must make the WebRTC offer.
	Offer bool        `json:"offer,omitempty"`
	ICE   []ICEServer `json:"ice,omitempty"`
	// Round goes into every Signal that follows this Join.
	Round int `json:"round,omitempty"`
	// Limit is how many seconds the call may still last. 0 means no limit.
	Limit int `json:"limit,omitempty"`

	Signal *SignalData `json:"signal,omitempty"`
	Sound  string      `json:"sound,omitempty"`
	Phone  *Phone      `json:"phone,omitempty"`
	Helm   *Helm       `json:"helm,omitempty"`
}

// ICEServer helps two phones find a path to each other.
type ICEServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// Flag is what a person flies: an emblem, the color behind it and its own color.
// It fills the whole screen of whoever they call.
type Flag struct {
	P string `json:"p"`
	A string `json:"a"`
	B string `json:"b"`
}

// Peer is the other side of a call.
type Peer struct {
	Contact string `json:"contact,omitempty"` // empty when they are not in the crew
	Name    string `json:"name"`
	Flag    Flag   `json:"flag"`
	Grown   bool   `json:"grown,omitempty"`
	Number  string `json:"number,omitempty"`
	Help    bool   `json:"help,omitempty"` // this is a call for help
	Ring    int    `json:"ring,omitempty"` // 1 to 5, a ring rhythm of their own
	Via     string `json:"via,omitempty"`  // "ahoy" or "number"
}

// Phone is everything a phone needs to know about itself.
type Phone struct {
	V      int    `json:"v"`
	Server string `json:"server"`          // version of the server
	Build  string `json:"build,omitempty"` // of the web app there; one that was loaded from another build is out of date
	You    struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Flag    Flag   `json:"flag"`
		Grown   bool   `json:"grown"`
		Captain bool   `json:"captain,omitempty"`
		// Chose is false until they have picked their flag themselves.
		Chose bool `json:"chose,omitempty"`
		// Locked says that the Helm wants its four digits from this phone.
		Locked bool `json:"locked,omitempty"`
		// Private says that no captain can play this phone's messages.
		Private bool `json:"private,omitempty"`
	} `json:"you"`
	Device   string            `json:"device"`
	Home     string            `json:"home"`
	Captains []string          `json:"captains,omitempty"` // the grown-ups who steer this home, for a kid's phone
	TZ       string            `json:"tz"`
	Look     map[string]string `json:"look"` // how this phone looks and sounds; the app decides what it means
	Now      Now               `json:"now"`
	Crew     []Mate            `json:"crew"`
	Messages []Message         `json:"messages"`
	Calls    []Recent          `json:"calls"` // the newest first
	Today    []Slot            `json:"today"` // the plan for today
	Asks     []Ask             `json:"asks"`  // what they asked the captains for
	// Emergency is set when this phone can call an emergency number.
	Emergency bool `json:"emergency"`
	// EmergencyDown is set as long as every line for that is out of order. The phone
	// may try, but must not say that it can.
	EmergencyDown bool `json:"emergencyDown,omitempty"`
	// EmergencyNumber is what to call for help here, where that isn't 911.
	EmergencyNumber string `json:"emergencyNumber,omitempty"`
	// Number is the ordinary phone number that rings this phone, if there is one.
	Number string `json:"number,omitempty"`
	// PushKey is what a browser needs so that it can be woken while it is closed.
	PushKey string `json:"pushKey,omitempty"`
}

// Now is the state of the house rules for one phone at this moment.
type Now struct {
	Mode   rules.Mode `json:"mode"`
	Label  string     `json:"label"`
	Who    rules.Who  `json:"who"`
	Until  *time.Time `json:"until,omitempty"` // when the mode changes
	Hushed *time.Time `json:"hushed,omitempty"`
	// Friends says that only friends are hushed.
	Friends bool `json:"friends,omitempty"`
	// Open is set while a captain has opened the phone for the whole crew.
	Open *time.Time `json:"open,omitempty"`
	// Rest is set while the kid does not want to be rung.
	Rest *time.Time `json:"rest,omitempty"`
	// FriendMinutes left today, or -1 for no limit.
	FriendMinutes int `json:"friendMinutes"`
	// OfMinutes is how many there were at the start of the day.
	OfMinutes int `json:"ofMinutes,omitempty"`
}

// Slot starts a stretch of the day, Start minutes after midnight.
type Slot struct {
	Start int        `json:"start"`
	Mode  rules.Mode `json:"mode"`
	Who   rules.Who  `json:"who"`
}

// Recent is a call this phone made or got.
type Recent struct {
	ID      string    `json:"id"`
	Peer    Peer      `json:"peer"` // with Contact while they are in the crew
	Out     bool      `json:"out,omitempty"`
	At      time.Time `json:"at"`
	Seconds int       `json:"seconds,omitempty"` // 0 when nobody talked
	Why     string    `json:"why,omitempty"`
}

// Ask is something that waits for a captain.
type Ask struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
	// Home, Digits: for "met", the other family's name and the four digits that
	// both families see.
	Home   string    `json:"home,omitempty"`
	Digits string    `json:"digits,omitempty"`
	At     time.Time `json:"at"`
}

// Kinds of Ask.
const (
	AskFriend = "friend" // a kid would like to call a friend, Name
	AskGrown  = "grown"  // or a grown-up, Name
	AskTime   = "time"   // a kid would like to call now, maybe somebody: Name
	AskOther  = "other"  // anything else, in the kid's own words: Name
	AskHelp   = "help"   // the kid pressed Help and nobody could answer
	AskMet    = "met"    // the family of a friend, Name, has said yes; the last yes is missing
)

// Mate is one person this phone may know.
type Mate struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Flag  Flag   `json:"flag"`
	Grown bool   `json:"grown,omitempty"`
	Via   string `json:"via"` // "ahoy" or "number"
	Key   int    `json:"key"` // 1 to 9, the key that calls them; 0 for none
	// Can says whether a call would go through right now.
	Can   bool       `json:"can"`
	Why   string     `json:"why,omitempty"`
	Say   string     `json:"say,omitempty"`
	Until *time.Time `json:"until,omitempty"`
	Break bool       `json:"break,omitempty"` // this phone is taking a break from them
	// Boss is true for a captain of this home. Nobody takes a break from them.
	Boss bool `json:"boss,omitempty"`
	// Here is true when one of their phones is switched on.
	Here bool `json:"here,omitempty"`
	// Backup is true when a line is ready to try if Ahoy can't reach them.
	Backup bool `json:"backup,omitempty"`
}

// Message is a recording somebody left.
type Message struct {
	ID      string    `json:"id"`
	From    Peer      `json:"from"`
	At      time.Time `json:"at"`
	Seconds int       `json:"seconds"`
	// Wave is how loud it is along the way: one digit, 0 to 9, for each piece.
	Wave  string `json:"wave,omitempty"`
	Heard bool   `json:"heard,omitempty"`
	// Listened is the captain who played it at the Helm.
	Listened string `json:"listened,omitempty"`
}
