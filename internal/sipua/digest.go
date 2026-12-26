package sipua

import (
	"errors"
	"fmt"
	"strings"

	"github.com/emiago/sipgo/sip"
	"github.com/icholy/digest"
)

// ErrBadCredentials: the server refused our name/password. Do not retry quickly:
// FreePBX ships fail2ban, which bans the family's IP after a handful of failures.
var ErrBadCredentials = errors.New("sip: user name or password refused")

// algorithm preference, strongest first. RFC 8760 lets a server send one
// WWW-Authenticate header per algorithm; sipgo's own helper reads only the first.
var algoRank = map[string]int{"SHA-512-256": 3, "SHA-256": 2, "MD5": 1, "": 1}

func pickChallenge(res *sip.Response) (chal *digest.Challenge, authHeader string, err error) {
	in, out := "WWW-Authenticate", "Authorization"
	if res.StatusCode == sip.StatusProxyAuthRequired {
		in, out = "Proxy-Authenticate", "Proxy-Authorization"
	}
	best := 0
	for _, h := range res.GetHeaders(in) {
		c, perr := digest.ParseChallenge(h.Value())
		if perr != nil {
			err = perr
			continue
		}
		c.Algorithm = strings.ToUpper(c.Algorithm)
		if r := algoRank[c.Algorithm]; r > best {
			best, chal = r, c
		}
	}
	if chal == nil {
		return nil, "", fmt.Errorf("sip: no usable %s challenge: %w", in, errors.Join(err, errors.New("unsupported algorithm")))
	}
	return chal, out, nil
}

// addAuth puts the answer to res's challenge on req (replacing an older answer).
func addAuth(req *sip.Request, res *sip.Response, user, pass string) (*digest.Challenge, error) {
	chal, name, err := pickChallenge(res)
	if err != nil {
		return nil, err
	}
	cred, err := digest.Digest(chal, digest.Options{
		Method: req.Method.String(), URI: req.Recipient.String(),
		Username: user, Password: pass, Count: 1,
	})
	if err != nil {
		return nil, err
	}
	req.RemoveHeader(name)
	req.AppendHeader(sip.NewHeader(name, cred.String()))
	return chal, nil
}

// checkAuth verifies an Authorization/Proxy-Authorization header we received.
func checkAuth(method, header, password string, chal *digest.Challenge) bool {
	c, err := digest.ParseCredentials(header)
	if err != nil || c.Nonce != chal.Nonce || c.Realm != chal.Realm {
		return false
	}
	ch := *chal
	ch.Algorithm = strings.ToUpper(c.Algorithm)
	want, err := digest.Digest(&ch, digest.Options{
		Method: method, URI: c.URI, Username: c.Username, Password: password,
		Cnonce: c.Cnonce, Count: c.Nc,
	})
	return err == nil && len(want.Response) > 0 && constEq(want.Response, c.Response)
}

func constEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := range len(a) {
		v |= a[i] ^ b[i]
	}
	return v == 0
}
