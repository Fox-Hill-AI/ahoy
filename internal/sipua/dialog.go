package sipua

import (
	"strconv"
	"strings"
	"time"

	"github.com/emiago/sipgo/sip"
)

// dialog is RFC 3261 section 12 state. It is the same for calls we made and calls
// we got, which is why it does not use sipgo's two Dialog*Session types: those never
// follow a changed remote Contact, answer only the first auth challenge and give up
// (without CANCEL) after ten provisional responses.
type dialog struct {
	callID              string
	localTag, remoteTag string
	local, remote       sip.Uri // From/To addresses
	localName           string
	localSeq, remoteSeq uint32
	target              sip.Uri  // remote Contact, refreshed by re-INVITE/UPDATE
	routes              []string // route set, in sending order
	transport           string
	dest                string // where to send when there is no route set ("" = follow target)
}

func (d *dialog) key() string { return d.callID + "|" + d.localTag }

// request builds an in-dialog request. seq 0 = next number.
func (d *dialog) request(m sip.RequestMethod, contact sip.Uri, seq uint32) *sip.Request {
	if seq == 0 {
		d.localSeq++
		seq = d.localSeq
	}
	r := sip.NewRequest(m, *d.target.Clone())
	for _, rt := range d.routes {
		r.AppendHeader(sip.NewHeader("Route", rt))
	}
	from := &sip.FromHeader{DisplayName: d.localName, Address: d.local}
	from.Params.Add("tag", d.localTag)
	r.AppendHeader(from)
	to := &sip.ToHeader{Address: d.remote}
	if d.remoteTag != "" {
		to.Params.Add("tag", d.remoteTag)
	}
	r.AppendHeader(to)
	id := sip.CallIDHeader(d.callID)
	r.AppendHeader(&id)
	r.AppendHeader(&sip.CSeqHeader{SeqNo: seq, MethodName: m})
	mf := sip.MaxForwardsHeader(70)
	r.AppendHeader(&mf)
	r.AppendHeader(&sip.ContactHeader{Address: contact})
	r.SetTransport(d.transport)
	if len(d.routes) > 0 {
		r.SetDestination(routeHost(d.routes[0], d.transport))
	} else if d.dest != "" {
		r.SetDestination(d.dest) // NAT: answer to where the peer's packets came from
	}
	return r
}

func routeHost(v, transport string) string {
	var u sip.Uri
	p := sip.NewParams()
	if _, err := sip.ParseAddressValue(v, &u, &p); err != nil {
		return ""
	}
	port := u.Port
	if port == 0 {
		port = 5060
		if strings.EqualFold(transport, "TLS") {
			port = 5061
		}
	}
	return u.Host + ":" + strconv.Itoa(port)
}

func routeSet(m interface{ GetHeaders(string) []sip.Header }, reverse bool) (out []string) {
	for _, h := range m.GetHeaders("Record-Route") {
		for v := range strings.SplitSeq(h.Value(), ",") {
			out = append(out, strings.TrimSpace(v))
		}
	}
	if reverse {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// ---- RFC 4028 session timer

type sessionTimer struct {
	interval time.Duration // 0 = off
	weDo     bool          // we send the refreshes
}

const minSE = 90 * time.Second // RFC 4028's floor

func parseSE(m interface{ GetHeader(string) sip.Header }) (d time.Duration, refresher string) {
	h := m.GetHeader("Session-Expires")
	if h == nil {
		h = m.GetHeader("x") // compact form
	}
	if h == nil {
		return 0, ""
	}
	v, params, _ := strings.Cut(h.Value(), ";")
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	for p := range strings.SplitSeq(params, ";") {
		if k, x, _ := strings.Cut(strings.TrimSpace(p), "="); strings.EqualFold(k, "refresher") {
			refresher = strings.ToLower(x)
		}
	}
	return time.Duration(n) * time.Second, refresher
}

func hasToken(m interface{ GetHeaders(string) []sip.Header }, name, token string) bool {
	for _, h := range m.GetHeaders(name) {
		for v := range strings.SplitSeq(h.Value(), ",") {
			if strings.EqualFold(strings.TrimSpace(v), token) {
				return true
			}
		}
	}
	return false
}

func seHeader(d time.Duration, refresher string) sip.Header {
	v := strconv.Itoa(int(d / time.Second))
	if refresher != "" {
		v += ";refresher=" + refresher
	}
	return sip.NewHeader("Session-Expires", v)
}
