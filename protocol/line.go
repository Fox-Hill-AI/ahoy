package protocol

// This is the string between Ahoy and a phone that somebody made, on any hardware
// that can open a WebSocket. The phone knows nothing about homes, crews and
// calls. It says what a hand does, and it plays what it gets. Ahoy does the rest:
// the dial tone, the sentences, the rules and the calls. docs/make-a-phone.md
// tells the same for people who build one.
//
// A phone opens one WebSocket to /api/v1/line and keeps it open. A text message
// is one JSON object with a "type". A binary message is sound, in both
// directions: 8000 samples a second, one channel, 20 ms in each message that
// Ahoy sends. Unknown types and fields must be ignored. When the connection ends
// the phone stops ringing: Ahoy says it again on the next one.

// Messages a homemade phone sends.
const (
	// LineHello comes first, and again after every reconnect. Secret, Name, Kind, Keys, Sound, Up, App.
	LineHello = "hello"
	// LineLift says that the handset is up, or that somebody pressed the button to talk.
	LineLift = "lift"
	// LineKey is one key that was pressed. Key.
	LineKey = "key"
	// LineHang says that the handset is down. Ahoy sends it too: then nobody is there
	// any more, and a phone without a handset goes quiet as if somebody had hung up.
	LineHang = "hang"
)

// Messages Ahoy sends to a homemade phone.
const (
	// LineIs answers a hello, and comes again when State has changed. State, and At and Near if there are any.
	LineIs = "is"
	// LineRing asks the phone to ring until LineQuiet comes or somebody lifts. Name, Number, Pattern.
	LineRing = "ring"
	// LineQuiet stops the ringing.
	LineQuiet = "quiet"
	// LineError says why Ahoy is about to hang up on the phone itself. Say.
	LineError = "error"
)

// How a homemade phone is doing, for a light on it.
const (
	LineNew   = "new"   // it belongs to nobody yet. Lift it, and it says what to do
	LineReady = "ready" // calls work
	LineWait  = "wait"  // calls don't work at the moment
)

// LineSecret goes in front of a phone's secret, and both together are its key at the server. Only the end of the string inside
// Ahoy may use such a key. So whoever has read the secret on a Wi-Fi can be that phone, but can't open anything else with it.
const LineSecret = "line:"

// How the sound looks on the string. Ahoy uses the one that the phone's hello names, both ways.
const (
	SoundUlaw = "ulaw" // G.711 mu-law, one byte a sample. What is used if the hello names none
	SoundPCM  = "pcm"  // plain samples, 16 bits, the low byte first
)

// Kinds of homemade phones.
const (
	KindHandset = "handset" // it hangs up when the handset is put down
	KindSpeaker = "speaker" // it talks into the room, and nobody has to hang up
)

// LineUp is a message from a homemade phone.
type LineUp struct {
	Type string `json:"type"`
	// Secret is how Ahoy knows this phone again: 32 random letters and digits that the phone makes once and keeps.
	Secret string `json:"secret,omitempty"`
	Name   string `json:"name,omitempty"`  // what it is called in the Helm
	Kind   string `json:"kind,omitempty"`  // KindHandset if it's empty
	Keys   bool   `json:"keys,omitempty"`  // it can dial any number
	Sound  string `json:"sound,omitempty"` // SoundUlaw if it's empty
	Up     bool   `json:"up,omitempty"`    // the handset is up now
	App    string `json:"app,omitempty"`   // the program on it and its version
	Key    string `json:"key,omitempty"`   // the key that was pressed: "0" to "9", "*" or "#"
}

// LineDown is a message to a homemade phone.
type LineDown struct {
	Type    string `json:"type"`
	State   string `json:"state,omitempty"`
	At      string `json:"at,omitempty"`      // the address of this Ahoy that works everywhere. It begins with https
	Near    string `json:"near,omitempty"`    // a shorter way to it from the same home, as address:port. Check that the certificate is the one of At
	Name    string `json:"name,omitempty"`    // who is calling
	Number  string `json:"number,omitempty"`  // the key that calls them back, or their phone number. Digits only
	Pattern int    `json:"pattern,omitempty"` // 1 to 5: a rhythm that belongs to the caller
	Say     string `json:"say,omitempty"`
}
