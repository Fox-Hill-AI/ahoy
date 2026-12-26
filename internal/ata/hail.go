package ata

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/emiago/sipgo/sip"
	"github.com/icholy/digest"
)

// A new adapter asks the whole home network who will set it up, each time it starts. The question is a SIP SUBSCRIBE to
// an address that everybody who wants to can listen to, and the answer is a NOTIFY with the web address of its settings.
// Phone systems call this "plug and play" or "PnP". With it, nobody has to type anything into an adapter.
var hailAddr = netip.MustParseAddrPort("224.0.1.75:5060")

const maxHails = 64 // adapters or attempts to remember. A home needs a handful

// hails remembers who asked how often.
type hails struct {
	times map[string]int // by hardware address and Call-ID
	told  map[string]bool
	first string    // the new adapter that may become ours
	since time.Time // when it asked
}

// hearHails answers adapters until ctx ends. Without the right to listen it only says so: there are other ways to set an
// adapter up.
func (b *Box) hearHails(ctx context.Context) {
	c, err := listenGroup(b.hail, b.ip)
	if err != nil {
		b.log.Warn("new adapters can't find us by themselves", "err", err)
		return
	}
	defer context.AfterFunc(ctx, func() { c.Close() })()
	defer c.Close()
	h := hails{times: map[string]int{}, told: map[string]bool{}}
	home := networkOf(b.ip)
	buf := make([]byte, 4096)
	for {
		size, from, err := c.ReadFromUDPAddrPort(buf)
		if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
		if !home.Contains(from.Addr()) { // from another network that this computer is on, such as a VPN
			continue
		}
		answer, n := b.answerHail(&h, buf[:size], from)
		if answer == "" {
			continue
		}
		if _, err := b.conn.WriteToUDPAddrPort([]byte(answer), from); err != nil {
			b.log.Debug("no answer to an adapter that asked for its settings", "err", err)
		}
		b.wg.Go(func() { b.tell(ctx, n, 50*time.Millisecond) }) // first the answer, then the news
	}
}

// networkOf gives the network that our address belongs to.
func networkOf(ip netip.Addr) netip.Prefix {
	as, _ := net.InterfaceAddrs()
	for _, a := range as {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr() == ip {
			return p.Masked()
		}
	}
	return netip.PrefixFrom(ip, ip.BitLen())
}

// tell sends the news until the adapter has said something to them, or there are newer ones.
func (b *Box) tell(ctx context.Context, n news, wait time.Duration) {
	m := []byte(n.text())
	for range 5 {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		b.mu.Lock()
		now := b.told[n.call]
		b.mu.Unlock()
		if now.seq != n.seq || now.over {
			return
		}
		if _, err := b.conn.WriteToUDPAddrPort(m, n.to); err != nil {
			b.log.Debug("no news for an adapter that asked for its settings", "err", err)
		}
		wait = max(500*time.Millisecond, 2*wait)
	}
}

var (
	hailMAC = regexp.MustCompile(`(?i)(?:^|[^0-9a-f])((?:000b82|c074ad|ec74d7|144cff)[0-9a-f]{6})(?:$|[^0-9a-f])`)
	models  = regexp.MustCompile(`\b(HT|[A-Z]{2,4})\d{3,4}`) // letters may follow, as in GRP2612W
)

// answerHail gives the answer for whoever sent m and the news that come after it, or none if m is not from an adapter
// that we may set up.
func (b *Box) answerHail(h *hails, m []byte, from netip.AddrPort) (answer string, n news) {
	msg, err := sip.ParseMessage(m)
	if err != nil {
		return
	}
	req, ok := msg.(*sip.Request)
	if !ok || req.Method != sip.SUBSCRIBE || !complete(req) || !from.Addr().IsPrivate() && !from.Addr().IsLoopback() && !from.Addr().IsLinkLocalUnicast() {
		return
	}
	event, about := "", ""
	if e := req.GetHeader("Event"); e != nil {
		event = e.Value()
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(event)), "ua-profile") {
		return
	}
	if a := req.GetHeader("User-Agent"); a != nil {
		about = a.Value()
	}
	about += " " + event
	// The question comes from every phone of that kind, also from an office phone somebody uses at home. Ours are only
	// the adapters of the one maker whose settings we know.
	mac := hailMAC.FindStringSubmatch(strings.ReplaceAll(strings.ReplaceAll(req.Recipient.User+" "+req.From().Address.User, "%3A", " "), "%3a", " "))
	if mac == nil {
		return
	}
	if k := models.FindStringSubmatch(about); k != nil && k[1] != "HT" {
		return
	}
	who := strings.ToLower(mac[1])
	if !b.cfg.Store.has(who) && !b.welcome(h, who) {
		if !h.told[who] && len(h.told) < maxHails {
			h.told[who] = true
			b.log.Info("an adapter that isn't ours asked for settings and got none", "mac", who, "from", from.Addr())
		}
		return
	}
	key := who + " " + string(*req.CallID())
	if len(h.times) >= maxHails {
		clear(h.times)
	}
	if h.times[key]++; h.times[key] == 1 {
		b.log.Info("an adapter asks for its settings", "mac", who, "from", from.Addr())
	}
	tag := sip.GenerateTagN(12)
	if _, has := req.To().Params.Get("tag"); !has {
		if req.To().Params == nil {
			req.To().Params = sip.NewParams()
		}
		req.To().Params.Add("tag", tag)
	}
	var vias strings.Builder
	for _, v := range req.GetHeaders("Via") {
		vias.WriteString("Via: " + v.Value() + "\r\n")
	}
	us := b.cfg.Listen.String()
	answer = fmt.Sprintf("SIP/2.0 200 OK\r\n%sFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %s\r\nContact: <sip:%s>\r\nExpires: 0\r\nContent-Length: 0\r\n\r\n",
		&vias, req.From().Value(), req.To().Value(), req.CallID().Value(), req.CSeq().Value(), us)
	n = news{mac: who, to: from, uri: "sip:" + from.String(), us: us, from: req.To().Value(), about: req.From().Value(), call: req.CallID().Value(), kind: plainKind, body: b.cfg.Settings}
	if c := req.Contact(); c != nil && c.Address.Host == from.Addr().String() { // nobody can send us to somebody else
		n.uri = c.Address.String()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	last := b.told[n.call]
	n.seq = last.seq + 1
	if last.kind == newerKind || h.times[key] > 2 { // it asks up to five times
		n.kind = newerKind
	}
	if len(b.told) >= maxHails {
		clear(b.told)
	}
	b.told[n.call] = n
	return answer, n
}

// The names for a message that holds only a web address. Newer systems of the same maker use one of their own.
const (
	plainKind = "application/url"
	newerKind = "application/x-gs-ucm-url"
)

// news is what we tell an adapter about its settings.
type news struct {
	mac     string
	to      netip.AddrPort
	uri, us string
	from    string // us, as the adapter knows us in this talk
	about   string // the adapter
	call    string
	kind    string
	body    string
	proof   string // that we know its password, if it wants to hear that
	seq     int    // counts what we have said in this talk
	over    bool   // it has given its last word
}

func (n news) text() string {
	return fmt.Sprintf("NOTIFY %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=%s;rport\r\nMax-Forwards: 70\r\nFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %d NOTIFY\r\nContact: <sip:%s>\r\nEvent: ua-profile;effective-by=0\r\nSubscription-State: terminated;reason=timeout\r\n%sContent-Type: %s\r\nContent-Length: %d\r\n\r\n%s",
		n.uri, n.us, sip.GenerateBranch(), n.from, n.about, n.call, n.seq, n.us, n.proof, n.kind, len(n.body), n.body)
}

// welcome tells whether an adapter that we have never seen may become ours. Somebody may already have one for another
// phone service, and setting that one up would cut it off. So we only take the first, unless we are told otherwise.
func (b *Box) welcome(h *hails, mac string) bool {
	if b.cfg.Welcome != nil {
		return b.cfg.Welcome(mac)
	}
	if !b.cfg.Store.Empty() {
		return false
	}
	if h.first != mac && time.Since(h.since) < 10*time.Minute { // the first may still be on its way to its settings
		return false
	}
	h.first, h.since = mac, time.Now()
	return true
}

// hailed looks at what an adapter says to its new settings address.
func (b *Box) hailed(res *sip.Response) {
	id := res.CallID()
	if id == nil || res.IsProvisional() {
		return
	}
	b.mu.Lock()
	n := b.told[id.Value()]
	b.mu.Unlock()
	if n.call == "" || n.over || uint32(n.seq) != res.CSeq().SeqNo {
		return
	}
	var err error
	next := n
	next.seq++
	switch {
	case res.IsSuccess():
		next.over = true
		b.log.Info("the adapter knows now where its settings are", "mac", n.mac)
	case res.StatusCode == sip.StatusUnauthorized && n.proof == "":
		// It wants to know who we are. One that we have set up before knows its own name and password.
		if next.proof, err = b.prove(n, res); err != nil {
			next.over = true
			b.log.Warn("the adapter wants a password for its settings address. It takes the one on its label", "mac", n.mac, "err", err)
		}
	case n.kind == plainKind && slices.Contains([]int{406, 415, 489}, res.StatusCode):
		next.kind, next.proof = newerKind, ""
	default:
		next.over = true
		b.log.Warn("the adapter won't take its settings address from us. A person can type in the password on its label", "mac", n.mac, "code", res.StatusCode, "why", res.Reason)
	}
	b.mu.Lock()
	same := b.told[n.call] == n // or the adapter has asked again
	if same {
		b.told[n.call] = next
	}
	b.mu.Unlock()
	if same && !next.over {
		b.wg.Go(func() { b.tell(b.ctx, next, 0) })
	}
}

// prove gives the answer to the adapter's question.
func (b *Box) prove(n news, res *sip.Response) (string, error) {
	if !b.cfg.Store.has(n.mac) {
		return "", errors.New("it is new")
	}
	// Our proof is also good for whoever asks the real adapter at the same time. So it only goes where that one was.
	if b.cfg.Store.at(n.mac) != n.to.Addr() {
		return "", errors.New("it has a new address")
	}
	a, err := b.cfg.Store.Adapter(n.mac, 1)
	if err != nil {
		return "", err
	}
	q := res.GetHeader("WWW-Authenticate")
	if q == nil {
		return "", errors.New("it doesn't say how")
	}
	c, err := digest.ParseChallenge(q.Value())
	if err != nil {
		return "", err
	}
	cred, err := digest.Digest(c, digest.Options{Method: "NOTIFY", URI: n.uri, Username: a.Ports[0].User, Password: a.Ports[0].Password})
	if err != nil {
		return "", err
	}
	return "Authorization: " + cred.String() + "\r\n", nil
}
