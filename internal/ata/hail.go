package ata

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/emiago/sipgo/sip"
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
	buf := make([]byte, 4096)
	for {
		n, from, err := c.ReadFromUDPAddrPort(buf)
		if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
		for i, m := range b.answerHail(&h, buf[:n], from) {
			if i > 0 {
				time.Sleep(50 * time.Millisecond) // first the answer, then the news
			}
			if _, err := b.conn.WriteToUDPAddrPort([]byte(m), from); err != nil {
				b.log.Debug("no answer to an adapter that asked for its settings", "err", err)
			}
		}
	}
}

var (
	hailMAC = regexp.MustCompile(`(?i)(?:^|[^0-9a-f])((?:000b82|c074ad|ec74d7|144cff)[0-9a-f]{6})(?:$|[^0-9a-f])`)
	models  = regexp.MustCompile(`\b(HT|[A-Z]{2,4})(\d{3,4})\b`)
)

// answerHail gives the messages for whoever sent m, or none if m is not from an adapter that we may set up.
func (b *Box) answerHail(h *hails, m []byte, from netip.AddrPort) []string {
	msg, err := sip.ParseMessage(m)
	if err != nil {
		return nil
	}
	req, ok := msg.(*sip.Request)
	if !ok || req.Method != sip.SUBSCRIBE || !complete(req) || !from.Addr().IsPrivate() && !from.Addr().IsLoopback() && !from.Addr().IsLinkLocalUnicast() {
		return nil
	}
	event, about := "", ""
	if e := req.GetHeader("Event"); e != nil {
		event = e.Value()
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(event)), "ua-profile") {
		return nil
	}
	if a := req.GetHeader("User-Agent"); a != nil {
		about = a.Value()
	}
	about += " " + event
	// The question comes from every phone of that kind, also from an office phone somebody uses at home. Ours are only
	// the adapters of the one maker whose settings we know.
	mac := hailMAC.FindStringSubmatch(strings.ReplaceAll(strings.ReplaceAll(req.Recipient.User+" "+req.From().Address.User, "%3A", " "), "%3a", " "))
	if mac == nil {
		return nil
	}
	if k := models.FindStringSubmatch(about); k != nil && k[1] != "HT" {
		return nil
	}
	who := strings.ToLower(mac[1])
	if !b.cfg.Store.has(who) && !b.welcome(who) {
		if !h.told[who] && len(h.told) < maxHails {
			h.told[who] = true
			b.log.Info("an adapter that isn't ours asked for settings and got none", "mac", who, "from", from.Addr())
		}
		return nil
	}
	key := who + " " + string(*req.CallID())
	if len(h.times) >= maxHails {
		clear(h.times)
	}
	h.times[key]++
	kind := "application/url"
	if n := h.times[key]; n > 2 { // it asks up to five times. Newer systems of the same maker use a name of their own
		kind = "application/x-gs-ucm-url"
	} else if n == 1 {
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
	ok200 := fmt.Sprintf("SIP/2.0 200 OK\r\n%sFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %s\r\nContact: <sip:%s>\r\nExpires: 0\r\nContent-Length: 0\r\n\r\n",
		&vias, req.From().Value(), req.To().Value(), req.CallID().Value(), req.CSeq().Value(), us)
	to := "sip:" + from.String()
	if c := req.Contact(); c != nil && c.Address.Host != "" {
		to = c.Address.String()
	}
	body := b.cfg.Settings
	news := fmt.Sprintf("NOTIFY %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=%s;rport\r\nMax-Forwards: 70\r\nFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %d NOTIFY\r\nContact: <sip:%s>\r\nEvent: ua-profile;effective-by=0\r\nSubscription-State: terminated;reason=timeout\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n%s",
		to, us, sip.GenerateBranch(), req.To().Value(), req.From().Value(), req.CallID().Value(), h.times[key], us, kind, len(body), body)
	return []string{ok200, news}
}

// welcome tells whether an adapter that we have never seen may become ours. Somebody may already have one for another
// phone service, and setting that one up would cut it off. So we only take the first, unless we are told otherwise.
func (b *Box) welcome(mac string) bool {
	if b.cfg.Welcome != nil {
		return b.cfg.Welcome(mac)
	}
	return b.cfg.Store.empty()
}

// hailed looks at what an adapter says to its new settings address.
func (b *Box) hailed(res *sip.Response) {
	switch {
	case res.IsSuccess():
		b.log.Info("the adapter knows now where its settings are")
	case res.StatusCode >= 300:
		b.log.Warn("the adapter won't take its settings address from us. It has to be typed on the phone's keys", "code", res.StatusCode, "why", res.Reason)
	}
}
