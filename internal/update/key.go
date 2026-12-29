package update

import (
	"crypto/ed25519"
	"encoding/base64"
)

// List is where Ahoy's own releases are. GitHub sends this address on to the newest one that is published: a draft or a
// release for testing is never there.
const List = "https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/update.json"

// makers is the public half of the key that signs releases, as deploy/sign prints it. The other half is a secret of the
// workflow that builds them. A fork that wants updates of its own puts its own key here, or into the build:
// -ldflags="-X github.com/Fox-Hill-AI/ahoy/internal/update.makers=..."
var makers = "XBP/pqYiBTW39JB5QGFdibHBBl0DYil0IRXgQ9gulv4="

// Makers is the key of whoever makes releases, or nil as long as there is none.
func Makers() ed25519.PublicKey {
	key, err := base64.StdEncoding.DecodeString(makers)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil
	}
	return key
}
