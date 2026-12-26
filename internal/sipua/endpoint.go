// Package sipua lets Ahoy be a telephone on somebody else's phone system: an
// extension of a PBX, or the customer of a phone company. The sipgo library
// supplies parsing, transports and transactions. Dialogs, SDP, RTP, session
// timers and registration live here.
package sipua

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
)

// Config of one SIP endpoint. Listen must be a concrete IPv4:port of this machine
// (use LocalIPFor to find the one that reaches the PBX).
type Config struct {
	Listen         string // "192.168.1.20:5070"; UDP and TCP
	Name           string // User-Agent
	TLS            *tls.Config
	AdvertiseIP    string        // IP written into SDP; empty = the Listen IP
	RTPMin, RTPMax int           // 0,0 = any port
	SessionExpires time.Duration // asked for in our INVITEs; default 30 min, never below 90 s
	Log            *slog.Logger
	// OnCall is called once per incoming call, on its own goroutine, while it rings.
	OnCall func(*Call)
	// Admit decides whether an INVITE from this source may ring at all.
	Admit func(req *sip.Request, tx sip.ServerTransaction) bool
	// Known says whether a provider sends calls from this address without knowing
	// anything we gave out. It is asked for every packet, so it must be quick. Nil
	// means nobody does.
	Known func(host string) bool
}

type Endpoint struct {
	cfg    Config
	ua     *sipgo.UserAgent
	srv    *sipgo.Server
	cli    *sipgo.Client
	ip     string
	port   int
	laddr  sip.Addr
	secret []byte // see gate.go
	cancel context.CancelFunc

	pingEvery, pingWait time.Duration // see holdRegistration

	mu     sync.Mutex
	calls  map[string]*Call  // Call-ID + "|" + our tag
	berths map[string]*berth // by the name and port of a server
}

// The library would write whole messages into the log, with the numbers people
// call. What a captain needs to know comes from us.
func init() { sip.SetDefaultLogger(slog.New(slog.DiscardHandler)) }

// It also refuses to send more than 1300 bytes over UDP. But an answer repeats
// every server that a call has come through. After four of them nobody could
// pick up, although a longer message arrives, too, in two pieces.
func init() { sip.UDPMTUSize = 4000 }

const maxCalls = 30 // at a time, over one line

const allow = "INVITE, ACK, CANCEL, BYE, OPTIONS, UPDATE, INFO, NOTIFY"

// LocalIPFor returns the local address the kernel would use to reach host.
func LocalIPFor(hostport string) (string, error) {
	c, err := net.Dial("udp4", hostport)
	if err != nil {
		return "", err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String(), nil
}

func NewEndpoint(cfg Config) (*Endpoint, error) {
	host, ps, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() {
		return nil, fmt.Errorf("sip: Listen needs a concrete IP, got %q", host)
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.AdvertiseIP == "" {
		cfg.AdvertiseIP = host
	}
	if cfg.SessionExpires == 0 {
		cfg.SessionExpires = 30 * time.Minute
	}
	cfg.SessionExpires = max(cfg.SessionExpires, minSE)
	// Bind before anything else, so a busy port is an error here and not a log line later.
	var pc net.PacketConn
	var ln net.Listener
	port := 0
	for try := 0; ; try++ {
		if pc, err = net.ListenPacket("udp4", net.JoinHostPort(host, ps)); err != nil {
			return nil, err
		}
		port = pc.LocalAddr().(*net.UDPAddr).Port
		if ln, err = net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(port))); err == nil {
			break
		}
		pc.Close()
		if ps != "0" || try > 20 { // with port 0 the TCP twin of a free UDP port may be taken
			return nil, err
		}
	}
	e := &Endpoint{cfg: cfg, ip: host, port: port, calls: map[string]*Call{}, berths: map[string]*berth{}, secret: []byte(strings.ToLower(rand.Text()[:16])),
		laddr: sip.Addr{IP: net.ParseIP(host), Port: port, Hostname: host}, pingEvery: 25 * time.Second, pingWait: 8 * time.Second}
	opts := []sipgo.UserAgentOption{sipgo.WithUserAgent(cfg.Name), sipgo.WithUserAgentHostname(host),
		sipgo.WithUserAgentTransportLayerOptions(sip.WithTransportLayerReadFilter(e.filter), sip.WithTransportLayerTLSServerName(e.certName)),
		sipgo.WithUserAgentTransactionLayerOptions(sip.WithTransactionLayerTerminateOnConnClose())}
	if cfg.TLS != nil {
		opts = append(opts, sipgo.WithUserAgenTLSConfig(cfg.TLS))
	}
	ua, err := sipgo.NewUA(opts...)
	if err != nil {
		return nil, err
	}
	e.ua = ua
	if e.srv, err = sipgo.NewServer(ua, sipgo.WithServerLogger(cfg.Log)); err != nil {
		return nil, err
	}
	if e.cli, err = sipgo.NewClient(ua, sipgo.WithClientHostname(host), sipgo.WithClientLogger(cfg.Log)); err != nil {
		return nil, err
	}
	whole := func(f sipgo.RequestHandler) sipgo.RequestHandler {
		return func(r *sip.Request, tx sip.ServerTransaction) {
			if complete(r) && r.From() != nil {
				f(r, tx)
			}
		}
	}
	e.srv.OnInvite(whole(e.onInvite))
	e.srv.OnAck(whole(func(r *sip.Request, _ sip.ServerTransaction) {
		if c := e.find(r); c != nil {
			c.onAck(r)
		}
	}))
	inDialog := func(f func(*Call, *sip.Request, sip.ServerTransaction)) sipgo.RequestHandler {
		return whole(func(r *sip.Request, tx sip.ServerTransaction) {
			if c := e.find(r); c != nil {
				f(c, r, tx)
				return
			}
			tx.Respond(sip.NewResponseFromRequest(r, 481, "Call/Transaction Does Not Exist", nil))
		})
	}
	e.srv.OnBye(inDialog((*Call).onBye))
	e.srv.OnUpdate(inDialog((*Call).onUpdate))
	e.srv.OnInfo(inDialog((*Call).onInfo))
	e.srv.OnCancel(whole(func(r *sip.Request, tx sip.ServerTransaction) { // sipgo handles the matching ones itself
		tx.Respond(sip.NewResponseFromRequest(r, 481, "Call/Transaction Does Not Exist", nil))
	}))
	e.srv.OnOptions(whole(func(r *sip.Request, tx sip.ServerTransaction) {
		res := sip.NewResponseFromRequest(r, 200, "OK", nil)
		res.AppendHeader(sip.NewHeader("Allow", allow))
		res.AppendHeader(sip.NewHeader("Accept", "application/sdp"))
		tx.Respond(res)
	}))
	// FreePBX and 3CX send voicemail NOTIFYs nobody asked for; answer 200 and drop.
	e.srv.OnNotify(whole(func(r *sip.Request, tx sip.ServerTransaction) {
		tx.Respond(sip.NewResponseFromRequest(r, 200, "OK", nil))
	}))
	e.srv.OnNoRoute(whole(func(r *sip.Request, tx sip.ServerTransaction) {
		res := sip.NewResponseFromRequest(r, 405, "Method Not Allowed", nil)
		res.AppendHeader(sip.NewHeader("Allow", allow))
		tx.Respond(res)
	}))
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	go e.srv.ServeUDP(pc)
	go e.srv.ServeTCP(&door{Listener: ln, e: e})
	go func() { <-ctx.Done(); pc.Close(); ln.Close() }()
	// ServeUDP has no "ready" signal. A request sent before it has stored the socket
	// makes sipgo try to bind the same port again ("address already in use").
	for range 500 {
		if c, _ := ua.TransportLayer().GetConnection("udp", pc.LocalAddr().String()); c != nil {
			c.TryClose()
			return e, nil
		}
		time.Sleep(time.Millisecond)
	}
	e.Close()
	return nil, errors.New("sip: UDP listener did not start")
}

func (e *Endpoint) Addr() string { return net.JoinHostPort(e.ip, strconv.Itoa(e.port)) }

// Close hangs up everything and stops.
func (e *Endpoint) Close() {
	e.mu.Lock()
	var cs []*Call
	for _, c := range e.calls {
		cs = append(cs, c)
	}
	e.mu.Unlock()
	var wg sync.WaitGroup
	for _, c := range cs {
		wg.Go(c.Hangup)
	}
	wg.Wait()
	e.cancel()
	e.ua.Close()
}

// complete says whether a message has the parts that every message must have. The
// library passes on those that don't.
func complete(m interface {
	Via() *sip.ViaHeader
	To() *sip.ToHeader
	CallID() *sip.CallIDHeader
	CSeq() *sip.CSeqHeader
}) bool {
	return m.Via() != nil && m.To() != nil && m.CallID() != nil && m.CSeq() != nil
}

func (e *Endpoint) find(r *sip.Request) *Call {
	tag, _ := r.To().Params.Get("tag")
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calls[r.CallID().Value()+"|"+tag]
}

// twice says that a call has come already, over another way: a server that knows
// two addresses of ours may ring both.
func (e *Endpoint) twice(r *sip.Request) bool {
	id := func(r *sip.Request) string {
		tag, _ := r.From().Params.Get("tag")
		return r.CallID().Value() + "|" + tag + "|" + r.CSeq().Value()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, c := range e.calls {
		if c.Incoming && id(c.Invite) == id(r) {
			return true
		}
	}
	return false
}

// busy says that a phone system which went mad must not use up this computer.
func (e *Endpoint) busy() bool { e.mu.Lock(); defer e.mu.Unlock(); return len(e.calls) >= maxCalls }

func (e *Endpoint) put(c *Call) { e.mu.Lock(); e.calls[c.key()] = c; e.mu.Unlock() }
func (e *Endpoint) drop(c *Call) {
	e.mu.Lock()
	delete(e.calls, c.key())
	e.mu.Unlock()
}

// prepare finishes a request for sending: the server it goes to, our UDP socket, a fresh Via with rport.
func (e *Endpoint) prepare(_ *sipgo.Client, r *sip.Request) error {
	e.steady(r)
	r.RemoveHeader("Via")
	via := &sip.ViaHeader{ProtocolName: "SIP", ProtocolVersion: "2.0", Transport: r.Transport(), Host: e.ip}
	if strings.EqualFold(r.Transport(), "UDP") {
		via.Port = e.port
		e.laddr.Copy(&r.Laddr) // one socket for everything: the PBX sees one source port
	}
	via.Params.Add("branch", sip.RFC3261BranchMagicCookie+e.tag())
	via.Params.Add("rport", "")
	r.PrependHeader(via)
	if r.GetHeader("User-Agent") == nil {
		r.AppendHeader(sip.NewHeader("User-Agent", e.cfg.Name))
	}
	r.SetBody(r.Body()) // writes Content-Length also when empty
	return nil
}

// roundTrip sends a non-INVITE request and waits for its final answer.
func (e *Endpoint) roundTrip(ctx context.Context, r *sip.Request) (*sip.Response, error) {
	res, err := e.cli.Do(ctx, r, e.prepare)
	if err == nil && !complete(res) {
		return nil, errOdd
	}
	return res, err
}

// Ping sends OPTIONS. Any answer, even 404 or 401, proves the path is alive. moved
// means the server now sees us at another address (new NAT mapping, new TCP connection).
func (e *Endpoint) Ping(ctx context.Context, a *Account) (moved bool, err error) {
	r := sip.NewRequest(sip.OPTIONS, a.registrarURI())
	e.outOfDialog(r, a, a.registrarURI())
	res, err := e.roundTrip(ctx, r)
	if err != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.port != 0 && r.Via() != nil && r.Via().Port != a.port, err
	}
	return a.learn(res), nil
}

func (e *Endpoint) outOfDialog(r *sip.Request, a *Account, to sip.Uri) {
	from := &sip.FromHeader{DisplayName: a.Display, Address: a.aor()}
	from.Params.Add("tag", sip.GenerateTagN(12))
	r.AppendHeader(from)
	to.UriParams = nil
	r.AppendHeader(&sip.ToHeader{Address: to})
	id := sip.CallIDHeader(sip.GenerateTagN(24))
	r.AppendHeader(&id)
	r.AppendHeader(&sip.CSeqHeader{SeqNo: 1, MethodName: r.Method})
	mf := sip.MaxForwardsHeader(70)
	r.AppendHeader(&mf)
	r.AppendHeader(&sip.ContactHeader{Address: a.contact(e)})
	r.SetTransport(a.transport())
	if a.Proxy != "" {
		r.SetDestination(a.Proxy)
	}
}

// Account is one extension or trunk on somebody else's calling platform.
type Account struct {
	Server    string // host or host:port of the registrar, e.g. "pbx.example:5060"
	Transport string // udp (default), tcp, tls
	User      string // extension / SIP user, goes into From, To and the request URI
	AuthUser  string // digest user name; empty = User. 3CX and some trunks differ
	Password  string
	Domain    string // From/To host when it is not Server's host
	Display   string
	Proxy     string // outbound proxy "host:port"; empty = Server
	SRTP      bool   // offer RTP/SAVP with SDES keys (needs TLS to mean anything)
	Expires   time.Duration

	mu         sync.Mutex
	contactURI sip.Uri // as the server sees us (Via received/rport)
	bound      string  // the contact that the server has from us, "" = none
	token      string
	port       int // ours when we registered. Another one now means that the TCP or TLS connection is a new one
}

func (a *Account) transport() string {
	if a.Transport == "" {
		return "UDP"
	}
	return strings.ToUpper(a.Transport)
}

func (a *Account) registrarURI() sip.Uri {
	host, port := a.Server, 0
	if h, p, err := net.SplitHostPort(a.Server); err == nil {
		host = h
		port, _ = strconv.Atoi(p)
	}
	u := sip.Uri{Scheme: "sip", Host: host, Port: port}
	if t := a.transport(); t != "UDP" {
		u.UriParams = sip.NewParams()
		u.UriParams.Add("transport", strings.ToLower(t))
	}
	return u
}

func (a *Account) domain() string {
	if a.Domain != "" {
		return a.Domain
	}
	return a.registrarURI().Host
}
func (a *Account) aor() sip.Uri { return sip.Uri{Scheme: "sip", User: a.User, Host: a.domain()} }
func (a *Account) authUser() string {
	if a.AuthUser != "" {
		return a.AuthUser
	}
	return a.User
}

func (a *Account) contact(e *Endpoint) sip.Uri {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token == "" {
		a.token = e.tag()[:20]
	}
	if a.contactURI.Host == "" {
		a.contactURI = sip.Uri{Scheme: "sip", Host: e.ip, Port: e.port}
	}
	u := a.contactURI
	u.User = a.token
	u.UriParams = nil
	if t := a.transport(); t != "UDP" {
		u.UriParams = sip.NewParams()
		u.UriParams.Add("transport", strings.ToLower(t))
	}
	return u
}

// Matches says whether an incoming request was sent to this account's contact.
func (a *Account) Matches(r *sip.Request) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.token != "" && r.Recipient.User == a.token
}

// learn takes our public address from the top Via of a response. true = it changed.
func (a *Account) learn(res *sip.Response) bool {
	via := res.Via()
	if via == nil {
		return false
	}
	host, _ := via.Params.Get("received")
	rp, _ := via.Params.Get("rport")
	port, _ := strconv.Atoi(rp)
	a.mu.Lock()
	defer a.mu.Unlock()
	if host == "" {
		host = a.contactURI.Host
	}
	if port == 0 {
		port = a.contactURI.Port
	}
	if host == a.contactURI.Host && port == a.contactURI.Port {
		return false
	}
	a.contactURI.Host, a.contactURI.Port = host, port
	return true
}

var (
	errTimeout = errors.New("sip: no answer from server")
	errOdd     = errors.New("sip: the server sent half an answer")
)
