package ata

import (
	"encoding/xml"
	"net"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"
)

// TestPlayAdapter plays a new adapter with a phone on it, for trying out the real programs. test/adapter.sh gives it a
// network of its own and a hardware address of the right maker. AHOY_ADAPTER is its address there, and AHOY_SHY makes it
// one that never asks around, so that only the password on its label helps.
func TestPlayAdapter(t *testing.T) {
	at := os.Getenv("AHOY_ADAPTER")
	if at == "" {
		t.Skip("only for test/adapter.sh")
	}
	ifs, _ := net.InterfaceAddrs()
	mac := ""
	is, _ := net.Interfaces()
	for _, i := range is {
		if i.Flags&net.FlagLoopback == 0 {
			mac = strings.ReplaceAll(i.HardwareAddr.String(), ":", "")
		}
	}
	t.Log("I am", mac, ifs)
	page := &fakePage{password: "abc12DEF", left: 5, http: httptest.NewUnstartedServer(nil)}
	page.http.Config.Handler = page
	l, err := net.Listen("tcp4", at+":443")
	if err != nil {
		t.Fatal(err)
	}
	page.http.Listener.Close()
	page.http.Listener = l
	page.http.StartTLS()
	defer page.http.Close()

	settings := ""
	if os.Getenv("AHOY_SHY") == "" {
		c, err := net.ListenPacket("udp4", at+":0")
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
		where := askFrom(t, netip.MustParseAddr(at), mac)
		t.Log("my settings are at", where)
		settings = fetchText(t, where+"cfg"+mac+".xml")
	} else {
		for end := time.Now().Add(time.Minute); settings == ""; time.Sleep(100 * time.Millisecond) {
			page.mu.Lock()
			if page.restarts > 0 {
				settings = page.settings
			}
			page.mu.Unlock()
			if time.Now().After(end) {
				t.Fatal("nobody has set me up")
			}
		}
		t.Log("somebody has set me up through my web page")
	}
	p := readSettings(t, settings)
	f := newFakeAt(t, netip.MustParseAddr(at), netip.MustParseAddrPort(p["P47"]), Port{User: p["P35"], Password: p["P34"]})
	if got := f.register(60); got != "SIP/2.0 200 OK" {
		t.Fatal(got)
	}
	t.Log("reported")
	time.Sleep(time.Second)
	rings := 0
	if f.get(func() { rings = f.rang }); rings > 0 { // a new box calls at once and says where to set it up
		f.lift()
		time.Sleep(12 * time.Second)
		words := 0
		f.get(func() {
			for _, b := range f.heard {
				if b != 0xff && b != 0x7f { // silence
					words++
				}
			}
		})
		f.hang()
		if t.Logf("it rang by itself, and I heard %d seconds of sound", words/8000); words < 20000 {
			t.Error("nobody spoke")
		}
		return
	}
	f.lift()
	time.Sleep(500 * time.Millisecond)
	f.dial('1')
	time.Sleep(time.Second)
	heard := 0
	f.get(func() { heard = len(f.heard) })
	f.hang()
	t.Log("heard", heard, "bytes")
	rang := false
	for end := time.Now().Add(10 * time.Second); !rang && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		f.get(func() { rang = f.rang > 0 })
	}
	t.Log("rang:", rang)
	if heard < 4000 || !rang {
		t.Error("the phone doesn't work")
	}
}

func readSettings(t *testing.T, s string) map[string]string {
	t.Helper()
	var x struct {
		Config struct {
			Items []struct {
				XMLName xml.Name
				Text    string `xml:",chardata"`
			} `xml:",any"`
		} `xml:"config"`
	}
	if err := xml.Unmarshal([]byte(s), &x); err != nil {
		t.Fatal(err)
	}
	p := map[string]string{}
	for _, i := range x.Config.Items {
		p[i.XMLName.Local] = i.Text
	}
	return p
}
