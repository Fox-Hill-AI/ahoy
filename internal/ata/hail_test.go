package ata

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/emiago/sipgo/sip"

	"github.com/Fox-Hill-AI/ahoy/line"
)

// hail is what an adapter sends to the whole network when it starts. The form is the maker's own example, which comes
// from a desk phone. Nobody has published the message of an HT801.
func hail(mac, model, at, call string, n int) string {
	return fmt.Sprintf("SUBSCRIBE sip:MAC%%3A%s@224.0.1.75 SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=z9hG4bK%d%s;rport\r\nFrom: <sip:MAC%%3A%s@224.0.1.75>;tag=77\r\nTo: <sip:MAC%%3A%s@224.0.1.75>\r\nCall-ID: %s\r\nCSeq: %d SUBSCRIBE\r\nContact: <sip:%s>\r\nMax-Forwards: 70\r\nExpires: 0\r\nUser-Agent: Grandstream %s 1.0.15.1\r\nEvent: ua-profile;profile-type=\"device\";vendor=\"Grandstream\";model=\"%s\";version=\"1.0.15.1\"\r\nAccept: application/url\r\nContent-Length: 0\r\n\r\n",
		mac, at, n, call, mac, mac, call, n, at, model, model)
}

func TestHailWho(t *testing.T) {
	store, _ := OpenStore("")
	b := New(Config{Listen: netip.MustParseAddrPort("192.168.1.20:5060"), Store: store, Settings: "http://192.168.1.20/"})
	h := &hails{times: map[string]int{}, told: map[string]bool{}}
	const at = "192.168.1.44:5060"
	ask := func(m, from string) []string { return b.answerHail(h, []byte(m), netip.MustParseAddrPort(from)) }

	got := ask(hail("C074AD123456", "HT801", at, "a", 1), at)
	if len(got) != 2 || !strings.HasPrefix(got[0], "SIP/2.0 200 OK\r\n") || !strings.HasPrefix(got[1], "NOTIFY sip:"+at+" SIP/2.0\r\n") {
		t.Fatalf("%q", got)
	}
	for i, m := range got {
		msg, err := sip.ParseMessage([]byte(m))
		if err != nil {
			t.Fatal(err)
		}
		if id := msg.CallID(); id == nil || string(*id) != "a" {
			t.Error("another call:", id)
		}
		if i == 0 {
			if tag, _ := msg.To().Params.Get("tag"); tag == "" {
				t.Error("the answer has no tag of ours")
			}
			continue
		}
		ours, _ := msg.From().Params.Get("tag")
		if theirs, _ := msg.To().Params.Get("tag"); theirs != "77" || !strings.Contains(got[0], ours) || ours == "" {
			t.Errorf("tags %q and %q", ours, theirs)
		}
		if string(msg.Body()) != "http://192.168.1.20/" {
			t.Errorf("body %q", msg.Body())
		}
	}
	kinds := ""
	for i := range 4 { // it asks again until it is content
		m := ask(hail("C074AD123456", "HT801", at, "a", 2+i), at)
		kinds += " " + head(m[1], "Content-Type")
	}
	if kinds != " application/url application/x-gs-ucm-url application/x-gs-ucm-url application/x-gs-ucm-url" {
		t.Error(kinds)
	}

	other := hail("C074AD999999", "HT801", at, "b", 1)
	for what, m := range map[string]string{
		"an office phone":             hail("C074AD123457", "GXP2140", at, "c", 1),
		"another maker":               strings.ReplaceAll(hail("000413123456", "snom370", at, "c", 1), "Grandstream", "snom"),
		"another question":            strings.Replace(hail("C074AD123457", "HT801", at, "c", 1), "Event: ua-profile", "Event: message-summary", 1),
		"another kind of message":     strings.ReplaceAll(hail("C074AD123457", "HT801", at, "c", 1), "SUBSCRIBE", "OPTIONS"),
		"a message without a Call-ID": without(hail("C074AD123457", "HT801", at, "c", 1), "Call-ID"),
		"nothing":                     "",
	} {
		if m := ask(m, at); m != nil {
			t.Errorf("%s gets %q", what, m)
		}
	}
	if m := ask(other, "8.8.8.8:5060"); m != nil {
		t.Error("somebody on the internet gets", m)
	}
	if ask(hail("c074ad123456", "HT801", at, "d", 1), at) == nil {
		t.Error("while there is none, a second try is fine")
	}
	store.Adapter("c074ad123456", 1)
	if ask(other, at) != nil {
		t.Error("a second adapter may belong to another phone service")
	}
	if ask(hail("C074AD123456", "HT801", at, "e", 1), at) == nil {
		t.Error("ours gets no answer after a restart")
	}
	b.cfg.Welcome = func(mac string) bool { return mac == "c074ad999999" }
	if ask(other, at) == nil {
		t.Error("the second one isn't welcome")
	}
}

// An adapter we know may want to hear its own password before it takes our word.
func TestHailProof(t *testing.T) {
	const mac, at = "c074ad123456", "192.168.1.44:5060"
	store, _ := OpenStore("")
	a, _ := store.Adapter(mac, 1)
	b := New(Config{Listen: netip.MustParseAddrPort("192.168.1.20:5060"), Store: store, Settings: "http://192.168.1.20/"})
	h := &hails{times: map[string]int{}, told: map[string]bool{}}
	first := b.answerHail(h, []byte(hail("C074AD123456", "HT801", at, "a", 1)), netip.MustParseAddrPort(at))[1]
	no := fmt.Sprintf("SIP/2.0 401 Unauthorized\r\nVia: %s\r\nFrom: %s\r\nTo: %s\r\nCall-ID: a\r\nCSeq: %s\r\nWWW-Authenticate: Digest realm=\"grandstream\", nonce=\"abc\", algorithm=MD5\r\nContent-Length: 0\r\n\r\n",
		head(first, "Via"), head(first, "From"), head(first, "To"), head(first, "CSeq"))
	msg, err := sip.ParseMessage([]byte(no))
	if err != nil {
		t.Fatal(err)
	}
	res := msg.(*sip.Response)
	n := b.told["a"]
	again, err := b.prove(n, res)
	if err != nil {
		t.Fatal(err)
	}
	ha1, ha2 := hash(a.Ports[0].User+":grandstream:"+a.Ports[0].Password), hash("NOTIFY:"+n.uri)
	if p := head(again, "Authorization"); !strings.Contains(p, hash(ha1+":abc:"+ha2)) || !strings.Contains(p, a.Ports[0].User) {
		t.Error(p)
	}
	if head(again, "CSeq") != "2 NOTIFY" || !strings.HasSuffix(again, "http://192.168.1.20/") {
		t.Error(again)
	}
	n.mac = "c074ad999999"
	if m, err := b.prove(n, res); err == nil {
		t.Error("a new one gets", m)
	}
	res.RemoveHeader("WWW-Authenticate")
	n.mac = mac
	if m, err := b.prove(n, res); err == nil {
		t.Error("without a question it gets", m)
	}
}

func FuzzHail(f *testing.F) {
	f.Add([]byte(hail("C074AD123456", "HT801", "192.168.1.44:5060", "a", 1)))
	b := New(Config{Listen: netip.MustParseAddrPort("192.168.1.20:5060"), Settings: "http://192.168.1.20/", Welcome: func(string) bool { return true }})
	b.cfg.Store, _ = OpenStore("")
	h := &hails{times: map[string]int{}, told: map[string]bool{}}
	f.Fuzz(func(t *testing.T, m []byte) {
		b.answerHail(h, m, netip.MustParseAddrPort("192.168.1.44:5060"))
		if len(h.times) > maxHails || len(h.told) > maxHails {
			t.Error("it remembers too much")
		}
	})
}

// A new adapter comes out of its box, and nobody types anything: it asks around, fetches its settings, and is there.
func TestNewAdapter(t *testing.T) {
	for _, picky := range []bool{false, true} { // one that knows only the newer name for the address
		t.Run(fmt.Sprint(picky), func(t *testing.T) {
			r := setup(t)
			r.stop()
			var web http.Handler
			page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { web.ServeHTTP(w, q) }))
			defer page.Close()
			r.hail = netip.AddrPortFrom(hailAddr.Addr(), freePort(t))
			r.settings = page.URL + "/"
			r.start()
			c := &Cable{Net: netip.MustParsePrefix("127.0.0.1/8"), SIP: r.addr, Store: r.store, Online: r.box.Online}
			web = c.Settings().Before(http.NotFoundHandler())

			const mac = "c074ad5e6f70"
			where := askAround(t, r.hail, mac, picky)
			if where != page.URL+"/" {
				t.Fatalf("the settings are at %q", where)
			}
			p := fetch(t, where+"cfg"+mac+".xml")
			if p["P1414"] != "1" {
				t.Error("it won't ask around the next time")
			}
			f := newFake(t, netip.MustParseAddrPort(p["P47"]), Port{User: p["P35"], Password: p["P34"]})
			if got := f.register(60); got != "SIP/2.0 200 OK" {
				t.Fatal(got)
			}
			l := <-r.found
			expect(t, l, "ready")
			if !r.box.Online(mac) || r.box.Online("c074ad5e6f71") {
				t.Error("online is wrong")
			}
			f.lift()
			expect(t, l, "lift")
			f.hang()
			expect(t, l, "hang")
			l.Ring(line.Caller{})
			expect(t, l, "ringing")
		})
	}
}

// askAround does what a new adapter does, and gives the address of its settings.
func askAround(t *testing.T, group netip.AddrPort, mac string, picky bool) string {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := throughLoopback(c); err != nil {
		t.Skip("no group messages on this computer:", err)
	}
	me := c.LocalAddr().String()
	buf := make([]byte, 4096)
	for n := 1; n <= 5; n++ {
		if _, err := c.WriteToUDPAddrPort([]byte(hail(strings.ToUpper(mac), "HT801", me, "new-"+mac, n)), group); err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		answered := false
		for {
			k, from, err := c.ReadFromUDPAddrPort(buf)
			if err != nil {
				break
			}
			m := string(buf[:k])
			if strings.HasPrefix(m, "SIP/2.0 200") {
				answered = true
				continue
			}
			if !strings.HasPrefix(m, "NOTIFY ") || !answered {
				t.Fatalf("got %q", m)
			}
			code := "200 OK"
			if picky && head(m, "Content-Type") != "application/x-gs-ucm-url" {
				code = "415 Unsupported Media Type"
			}
			c.WriteToUDPAddrPort([]byte(fmt.Sprintf("SIP/2.0 %s\r\nVia: %s\r\nFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %s\r\nContent-Length: 0\r\n\r\n",
				code, head(m, "Via"), head(m, "From"), head(m, "To"), head(m, "Call-ID"), head(m, "CSeq"))), from)
			if code == "200 OK" {
				_, body, _ := strings.Cut(m, "\r\n\r\n")
				return body
			}
			break
		}
	}
	t.Fatal("nobody answers")
	return ""
}

func fetch(t *testing.T, url string) map[string]string {
	t.Helper()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	q, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	q.Header.Set("User-Agent", "Grandstream Model HW HT801 V2.0A SW 1.0.15.1 DevId c074ad5e6f70")
	res, err := http.DefaultClient.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		t.Fatal(url, res.Status)
	}
	var x struct {
		Config struct {
			Items []struct {
				XMLName xml.Name
				Text    string `xml:",chardata"`
			} `xml:",any"`
		} `xml:"config"`
	}
	if err := xml.Unmarshal(b, &x); err != nil {
		t.Fatal(err)
	}
	p := map[string]string{}
	for _, i := range x.Config.Items {
		p[i.XMLName.Local] = i.Text
	}
	return p
}
