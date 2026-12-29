package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/chest"
	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/hat"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
	"github.com/Fox-Hill-AI/ahoy/internal/outside"
	"github.com/Fox-Hill-AI/ahoy/internal/relay"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/internal/update"
	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/web"
)

// localServer is what the telephones at a box call the server in the same program. It isn't an address anybody can
// open: it only has to stay the same when the real one changes.
const localServer = "http://localhost"

func runBox(ctx context.Context, args []string) error {
	f := newFlags("box", "All of Ahoy in one small computer at home: the server, a free secure address and, if you like, a\nphone. Set it up from a cell phone on the same network, at http://"+gangway.Name)
	var b given
	dir := f.data()
	f.StringVar(&b.listen, "listen", ":80", "`address` of the page that sets the box up. Phone adapters find it on port 80 only")
	f.StringVar(&b.cable, "cable", "", "the network `port` of this computer that the phone adapter is plugged into, such as eth1. Leave it out when the adapter is plugged into your router")
	moor := f.String("mooring", "", "`path` to the program that looks after this computer's networks, when there is one, as on the memory card: "+mooring.Socket)
	card := f.String("card", "", "a `folder` with phone.txt, settings that a person can change with any computer")
	f.StringVar(&b.emergency, "emergency", "911", "`numbers` that are emergency calls where you live, with commas")
	f.IntVar(&b.relayPort, "relay-port", 3478, "UDP `port` that helps phones at home")
	updates := f.String("updates", update.List, "the `address` of the list of newer versions, for the Helm. Say off, and this box never looks there")
	tests := f.tests()
	self := f.self()
	debug := f.Bool("debug", false, "say more in the log")
	if err := f.parse(args); err != nil {
		return err
	}
	if f.NArg() > 0 {
		return fmt.Errorf("%q is not a setting", f.Arg(0))
	}
	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	b.log = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	var err error
	b.dir, b.keeper = *dir, os.Getenv("AHOY_KEEPER")
	if b.tests = *tests; *updates != "off" {
		b.updates = *updates
	}
	if b.self, err = self(*card, b.log); err != nil {
		return err
	}
	if b.phone, err = ata.ReadPhone(filepath.Join(*card, "phone.txt")); err != nil {
		b.log.Warn("left out a line about the phone", "error", err)
	}
	if *moor != "" {
		b.harbor = mooring.Dial(*moor)
	}
	return lives(ctx, b)
}

// lives runs one box after the other, because a box that gets a copy of an older one starts over with it.
func lives(ctx context.Context, g given) error {
	for ctx.Err() == nil {
		b := &box{given: g, began: time.Now(), secret: store.NewSecret(), front: &front{}}
		err := b.live(ctx)
		switch {
		case errors.Is(err, errWrecked):
			b.log.Error("trying again in a minute", "error", err)
			if err := b.wreck(ctx, time.Minute); err != nil {
				return err
			}
		case !errors.Is(err, errCopied):
			return err
		}
	}
	return nil
}

// errCopied ends a life when there is a copy to go on with.
var errCopied = errors.New("starting again with the copy")

// errWrecked means that the box can't read what it remembers. Memory cards wear out.
var errWrecked = errors.New("the box can't read its card")

func (b *box) live(ctx context.Context) error {
	copied, err := chest.Settle(b.dir)
	if err != nil {
		return fmt.Errorf("can't put the copy in place: %w", err)
	}
	for _, p := range []string{".box-*", ".adapters-*", "bridge-*"} { // half a file, from when the power went
		half, _ := filepath.Glob(filepath.Join(b.dir, p))
		for _, f := range half {
			_ = os.Remove(f)
		}
	}
	_, missing := os.Stat(filepath.Join(b.dir, "ahoy.db"))
	db, err := open(b.dir, true)
	if err != nil {
		if missing == nil && !errors.Is(err, store.ErrNewer) {
			err = errors.Join(errWrecked, err)
		}
		return err
	}
	defer db.Close()
	b.db = db
	if b.store, err = ata.OpenStore(filepath.Join(b.dir, "adapters.json")); err != nil {
		return errors.Join(errWrecked, err)
	}
	if err := b.recall(); err != nil {
		return errors.Join(errWrecked, err)
	}
	b.renewal = b.renew(b)
	if copied {
		b.log.Info("this box goes on with what is in the copy")
		// The adapter still has the passwords of the other box, or of this one before the copy came. And it may be
		// younger than the copy.
		if err := b.keep(func(k *kept) {
			if k.Home != "" && !b.store.Empty() {
				k.Wake = b.began.Unix()
			}
			k.Next, k.Worked, k.Back = "", "", "" // that was about the other box
		}); err != nil {
			return err
		}
		b.welcome = b.began.Add(time.Hour)
	}
	if b.elsewhere() {
		b.log.Error("the family here belongs to the server with an address of its own, which is off now. To go back to it: systemctl disable --now ahoy-box, then systemctl enable --now ahoy")
	}
	if b.self != nil {
		b.more = append(slices.Clip(b.more), b.front.hat(*b.self))
	}
	return b.run(ctx)
}

// box is a whole phone company for one family. Its parts run side by side, and each starts again by itself when
// something it depends on has changed.
type box struct {
	given
	db      *store.DB
	store   *ata.Store
	secret  string // between the telephones and the server
	front   *front
	began   time.Time
	upSince time.Time // a handset is up without a call. See quiet
	way     *outside.Way

	renewal *renewal // nil where updates come some other way

	mu       sync.Mutex
	kept     kept
	us       netip.Prefix // our address at home
	named    bool         // gangway.Name works
	now      *company
	inside   string       // where the server listens for our own telephones
	visitors net.Listener // connections from outside
	cert     outside.Certificate
	nearby   string // where phones at home reach the server without the internet, or empty
	door     *door  // of now
	bridge   *bridge.Bridge
	settings *ata.Settings
	without  time.Time // since when no telephone is here
	step     outside.Step
	since    time.Time // when step began
	token    string    // for the first captain
	found    []ata.Found
	install  string
	left     int
	busy     bool
	welcome  time.Time // until then, one more adapter may come
	lost     lost
	asked    asked
	filling  bool // somebody is sending us a copy
	ending   bool // the copy is here, and nobody can become the first captain any more

	moored    mooring.State   // what b.harbor said last
	seen      bool            // it has said something
	last      mooring.Cable   // what was on the cable when something was: "adapter", "router" or nothing yet
	adrift    time.Time       // since when the box is on no home network at all
	announced map[string]bool // what the telephones have rung for, about the Wi-Fi

	life context.Context //nolint:containedctx // as long as run runs
	end  context.CancelCauseFunc
	all  *sync.WaitGroup // what run waits for, nil when it does already
}

// given is what a box is told when it starts.
type given struct {
	log       *slog.Logger
	dir       string
	phone     ata.Phone
	self      *hat.Config // this computer is a telephone itself, with a sound board on top or any sound card
	listen    string
	cable     string
	harbor    mooring.Harbor // looks after our networks, nil when somebody else does
	emergency string
	relayPort int
	keeper    string                // the folder of whoever starts us and tries out new versions, see package update
	updates   string                // address of the list of new versions, or empty
	tests     bool                  // a captain may send test builds
	tune      func(*outside.Config) // for tests
	more      []line.Provider       // telephones besides those on adapters
	loopback  bool                  // tests have no other network
	quay      string                // the port for phones at home, nearPort if it's empty
}

// kept is what a box remembers about itself, next to the family's data.
type kept struct {
	Where  string `json:"where,omitempty"`  // "here", "there", or "" while nobody has said so
	Server string `json:"server,omitempty"` // there
	Name   string `json:"name,omitempty"`   // our own address
	Home   string `json:"home,omitempty"`   // where telephones last found us
	Wake   int64  `json:"wake,omitempty"`   // when this box took over from another one, until a telephone is here: the adapter has to start again

	Next   string `json:"next,omitempty"`   // a new version that is about to start or on trial
	Worked string `json:"worked,omitempty"` // what worked before it came, see box.works
	Back   string `json:"back,omitempty"`   // a new version that didn't go well, until a captain has seen that
}

const (
	here  = "here"
	there = "there"
)

// elsewhere is true when "ahoy serve" has a family in this folder. A box can't take it over: all phones of that family
// know it by the address that the server has.
func (b *box) elsewhere() bool {
	_, home, err := b.owner()
	return err == nil && home && b.memory().Where == ""
}

func (b *box) file() string { return filepath.Join(b.dir, "box.json") }

func (b *box) recall() error {
	raw, err := os.ReadFile(b.file())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &b.kept)
	}
	return err
}

// keep changes what is remembered. The new file replaces the old one in one step.
func (b *box) keep(change func(*kept)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := b.kept
	change(&k)
	if k == b.kept {
		return nil
	}
	raw, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(b.dir, ".box-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // gone already when all went well
	_, err = f.Write(append(raw, '\n'))
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), b.file()); err != nil {
		return err
	}
	b.kept = k
	return nil
}

func (b *box) memory() kept { b.mu.Lock(); defer b.mu.Unlock(); return b.kept }

func (b *box) home() netip.Prefix { b.mu.Lock(); defer b.mu.Unlock(); return b.us }

func (b *box) run(ctx context.Context) error {
	var all sync.WaitGroup
	defer all.Wait()
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	defer func() { b.mu.Lock(); b.all = nil; b.mu.Unlock() }()
	b.life, b.end, b.all = ctx, stop, &all
	b.without, b.since = b.began, b.began
	c := outside.Config{Dir: filepath.Join(b.dir, "outside"), Host: "ahoy", Log: b.log, Changed: b.stepped, Open: b.opened}
	if b.tune != nil {
		b.tune(&c)
	}
	b.way = outside.New(c)

	page := b.byAddress(gangway.HomeOnly(b.madeHere(b.adaptersFirst(gangway.Handler(b, web.App(), b.isUs)))))
	ln, err := net.Listen(b.dialect(), b.listen)
	if err != nil {
		return fmt.Errorf("the page that sets the box up can't use its port. Another program may have it: choose another with --listen (%w)", err)
	}
	defer ln.Close()
	all.Go(func() { _ = serveHTTP(ctx, b.log, ln, page) })

	all.Go(func() { b.watchHome(ctx) })
	if b.harbor != nil {
		all.Go(func() { b.watchHarbor(ctx) })
	}
	type place struct {
		berth
		server string
	}
	all.Go(func() {
		follow(ctx, b.log, "telephones", func() (place, bool) {
			b.mu.Lock()
			defer b.mu.Unlock()
			at, ok := b.berth()
			p := place{at, localServer}
			if b.kept.Where == there {
				p.server = b.kept.Server
			}
			return p, ok
		}, func(ctx context.Context, p place) error { return b.telephones(ctx, p.berth, p.server) })
	})
	if b.front.other != nil {
		all.Go(func() {
			follow(ctx, b.log, "lights", func() (bool, bool) { ok := b.home().IsValid(); return ok, !ok }, func(ctx context.Context, _ bool) error { return b.front.other.Alone(ctx) })
		})
	}
	all.Go(func() {
		follow(ctx, b.log, "name", func() (netip.Addr, bool) { a := b.home().Addr(); return a, a.IsValid() && !b.loopback }, b.announce)
	})
	all.Go(func() {
		follow(ctx, b.log, "address", func() (string, bool) { w := b.memory().Where; return w, w == here }, func(ctx context.Context, _ string) error { return b.way.Run(ctx) })
	})
	all.Go(func() {
		follow(ctx, b.log, "server", func() (string, bool) { k := b.memory(); return k.Name, k.Where == here && k.Name != "" }, b.serve)
	})
	all.Go(func() { follow(ctx, b.log, "way for phones at home", b.shore, b.near) })
	all.Go(func() { b.afterUpdate(ctx) })
	<-ctx.Done()
	if err := context.Cause(ctx); errors.Is(err, errCopied) {
		return err
	}
	return nil
}

// follow runs f with what now says, for as long as it says so. When f ends by itself it is started again.
func follow[T comparable](ctx context.Context, log *slog.Logger, what string, now func() (T, bool), f func(context.Context, T) error) {
	const look = 500 * time.Millisecond
	wait := time.Second
	for ctx.Err() == nil {
		x, ok := now()
		if !ok {
			pause(ctx, look)
			continue
		}
		began := time.Now()
		run, stop := context.WithCancel(ctx)
		ended := make(chan error, 1)
		go func() { ended <- f(run, x) }()
		for going := true; going; {
			select {
			case err := <-ended:
				going = false
				if y, ok := now(); ctx.Err() == nil && ok && x == y {
					if time.Since(began) > time.Minute {
						wait = time.Second
					}
					log.Warn("stopped, starting again", "part", what, "error", err, "in", wait)
					pause(ctx, wait)
					wait = min(2*wait, time.Minute)
				}
			case <-time.After(look):
				if y, ok := now(); !ok || x != y {
					stop()
					<-ended
					going, wait = false, time.Second
				}
			}
		}
		stop()
	}
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func serveHTTP(ctx context.Context, log *slog.Logger, ln net.Listener, h http.Handler) error {
	s := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelDebug)}
	defer context.AfterFunc(ctx, func() { _ = s.Close() })()
	return s.Serve(ln)
}

/* ---------- where we are ---------- */

// watchHome notices when the router gives us another address.
func (b *box) watchHome(ctx context.Context) {
	for ctx.Err() == nil {
		us, err := home()
		if b.loopback {
			us, err = netip.MustParsePrefix("127.0.0.1/8"), nil
		}
		b.mu.Lock()
		if err == nil && us != b.us { // without a network the last address stays: it usually comes back
			b.us = us
			b.log.Info("set up this box in a web browser on the same network", "address", "http://"+gangway.Name, "or", b.numbers())
		}
		b.mu.Unlock()
		b.watchPhones()
		pause(ctx, 3*time.Second)
	}
}

// watchPhones notices since when no telephone is here, and where the telephones last found us.
func (b *box) watchPhones() {
	b.mu.Lock()
	is := false
	if b.bridge != nil {
		is = slices.ContainsFunc(b.bridge.Telephones(), func(t bridge.Telephone) bool { return t.Here })
	}
	switch {
	case is:
		b.without = time.Time{}
	case b.without.IsZero():
		b.without = time.Now()
	}
	berth, _ := b.berth()
	at := berth.net.Addr().String()
	b.mu.Unlock()
	if is && berth.net.IsValid() {
		if err := b.keep(func(k *kept) { k.Home, k.Wake = at, 0 }); err != nil {
			b.log.Error("can't remember where the telephones are", "error", err)
		}
	}
}

// numbers is our own page's address, or empty while there is no network. Hold b.mu.
func (b *box) numbers() string {
	if !b.us.IsValid() {
		return ""
	}
	host := b.us.Addr().String()
	if _, port, err := net.SplitHostPort(b.listen); err == nil && port != "80" {
		host = net.JoinHostPort(host, port)
	}
	return "http://" + host
}

func (b *box) announce(ctx context.Context, us netip.Addr) error {
	name := func(ok bool) { b.mu.Lock(); b.named = ok; b.mu.Unlock() }
	defer name(false)
	err := gangway.Announce(ctx, us, func() { name(true) })
	if errors.Is(err, gangway.ErrTaken) {
		b.log.Warn("another box here is called "+gangway.Name+", so this one only has its number", "address", us)
		pause(ctx, 10*time.Minute)
	}
	return err
}

func (b *box) isUs(host string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return host == gangway.Name || host == "ahoy" || host == "localhost" || host == "127.0.0.1" || host == b.us.Addr().String()
}

/* ---------- the server ---------- */

// serve runs the server under our own address.
func (b *box) serve(ctx context.Context, name string) error {
	at := "https://" + name
	if err := b.db.Do(func(tx *store.Tx) error { return tx.Set("url", []byte(at)) }); err != nil {
		return err
	}
	in, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	d := newDoor()
	site, turns := relay.Split(d, nil)
	t := terms{db: b.db, log: b.log, at: at, secure: true, relayPort: b.relayPort, turns: turns, emergency: b.emergency, box: b.secret, copy: b.pack, near: func() netip.Addr { return b.home().Addr() }, nearby: b.isNearby}
	if b.renewal != nil {
		t.update = b.renewal
	}
	c, err := found(t)
	if err != nil {
		_ = site.Close()
		_ = in.Close()
		return err
	}
	b.mu.Lock()
	b.now, b.inside, b.door = c, in.Addr().String(), d
	if b.visitors != nil {
		d.open(b.visitors)
	}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.now, b.inside, b.door = nil, "", nil
		b.mu.Unlock()
	}()
	b.log.Info("Ahoy is running", "version", version, "address", at)
	return c.run(ctx, site, in)
}

// opened is told when connections from outside can come in.
func (b *box) opened(name string, on net.Listener, cert outside.Certificate) {
	b.mu.Lock()
	b.visitors, b.cert = on, cert
	if b.door != nil && b.kept.Name == name {
		b.door.open(on)
	}
	b.mu.Unlock()
	if err := b.keep(func(k *kept) { k.Name = name }); err != nil {
		b.log.Error("can't remember our address", "error", err)
	}
}

func (b *box) stepped(s outside.State) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if s.Step != b.step {
		b.step, b.since = s.Step, time.Now()
	}
}

// door is a listener that gets its connections from another one, which comes later and may change.
type door struct {
	in     chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newDoor() *door { return &door{in: make(chan net.Conn), closed: make(chan struct{})} }

func (d *door) open(ln net.Listener) {
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			select {
			case d.in <- c:
			case <-d.closed:
				_ = c.Close()
				return
			}
		}
	}()
}

func (d *door) Accept() (net.Conn, error) {
	select {
	case c := <-d.in:
		return c, nil
	case <-d.closed:
		return nil, net.ErrClosed
	}
}

func (d *door) Close() error   { d.once.Do(func() { close(d.closed) }); return nil }
func (d *door) Addr() net.Addr { return &net.TCPAddr{} }

// owner is the home this box belongs to. ok is false while there is none. When the family's data can't be read, that is
// an error: there may well be a family.
func (b *box) owner() (h store.Home, ok bool, err error) {
	err = b.db.Do(func(tx *store.Tx) error {
		id, _, err := tx.Setting(store.OwnerKey)
		if err != nil {
			return err
		}
		all, err := tx.Homes()
		for _, x := range all {
			if x.ID == string(id) {
				h, ok = x, true
			}
		}
		return err
	})
	if err != nil {
		b.log.Error("can't read the family's data", "error", err)
	}
	return h, ok && err == nil, err
}

/* ---------- the telephones ---------- */

// berth is where the phone adapters are.
type berth struct {
	net   netip.Prefix // our address there
	port  string       // the network port of the cable that ends in the adapter, or empty when the adapter is in the home network
	guard bool         // we have to look ourselves that nobody else is on that cable
}

// berth is nowhere, and ok is false, as long as nobody knows what is on the cable. Hold b.mu.
func (b *box) berth() (at berth, ok bool) {
	switch {
	case b.cable != "":
		return berth{mooring.Phone, b.cable, true}, b.us.IsValid() // the telephones read out where our page is
	case b.harbor == nil || b.last == mooring.Router:
		return berth{net: b.us}, b.us.IsValid()
	case b.loopback:
		return berth{net: netip.MustParsePrefix("127.0.0.1/8")}, b.last == mooring.Adapter
	}
	return berth{mooring.Phone, adapterPort, false}, b.last == mooring.Adapter
}

// adapterPort is the only network socket of a Raspberry Pi.
const adapterPort = "eth0"

// telephones looks after the family's old phones at one place and for one server.
func (b *box) telephones(ctx context.Context, where berth, at string) error {
	own := at == localServer
	conf := bridge.Config{Server: at, Dir: b.dir, Name: "Home phone", Label: nameOf, App: "Ahoy Box " + version, Log: b.log, Show: b.front.sign, Media: media.Config{Loopback: b.loopback}}
	if own {
		conf.Secret, conf.Dial, conf.Welcome = b.secret, b.dialInside, b.greeting
		conf.ICE = b.ways
	}
	if b.harbor != nil {
		conf.Wifi, conf.MayOpen, conf.OpenWifi, conf.Ashore = b.wifi, b.mayOpen, b.openWifi, mooring.Own.Addr()
	}
	br, err := bridge.New(ctx, conf)
	if err != nil {
		return err
	}
	sip := netip.AddrPortFrom(where.net.Addr(), 5060)
	web := everywhere(b.listen) // then we answer there already
	settings := ""
	if web || where.port == "" {
		settings = "http://" + where.net.Addr().String() + "/"
	}
	exchange := ata.New(ata.Config{Listen: sip, Store: b.store, Settings: settings, Welcome: b.mayCome, Log: b.log})
	link := &ata.Cable{Interface: where.port, Net: where.net, SIP: sip, Store: b.store, Phone: b.phone, Where: exchange.Where, Zone: b.zone, Log: b.log, Trouble: b.front.cable, Guarded: !where.guard, Web: web}
	var adapters line.Provider = exchange
	if b.self != nil {
		adapters = besides{exchange, b.log}
	}
	b.mu.Lock()
	b.bridge, b.without = br, time.Now()
	b.settings = link.Settings()
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.bridge, b.settings = nil, nil
		b.mu.Unlock()
	}()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	served := make(chan error, 1)
	if where.port != "" {
		go func() { defer stop(); served <- link.Serve(ctx) }()
	} else {
		served <- nil
	}
	err = br.Run(ctx, append(line.Providers{adapters}, b.more...))
	stop()
	if e := <-served; err == nil && !errors.Is(e, context.Canceled) {
		err = e
	}
	return err
}

// besides are the phone adapters of a computer that is a telephone itself. That one goes on working when another program,
// such as an Asterisk, has the port for adapters.
type besides struct {
	line.Provider
	log *slog.Logger
}

// Run implements line.Provider.
func (s besides) Run(ctx context.Context, found func(line.Line)) error {
	for said := false; ; said = true {
		err := s.Provider.Run(ctx, found)
		if !errors.Is(err, syscall.EADDRINUSE) {
			return err
		}
		if !said {
			s.log.Warn("another program has the port for phone adapters, so none can be used here. This phone works all the same", "error", err)
		}
		pause(ctx, 10*time.Second)
		if ctx.Err() != nil {
			return nil
		}
	}
}

// everywhere says whether our page listens at port 80 of every address of this computer.
func everywhere(listen string) bool {
	host, port, err := net.SplitHostPort(listen)
	at, bad := netip.ParseAddr(host)
	return err == nil && port == "80" && (host == "" || bad == nil && at.IsUnspecified())
}

// adaptersFirst gives phone adapters their settings, and everybody else the page.
func (b *box) adaptersFirst(page http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		s := b.settings
		b.mu.Unlock()
		if s != nil {
			s.Before(page).ServeHTTP(w, r)
			return
		}
		page.ServeHTTP(w, r)
	})
}

// mayCome lets the very first adapter in by itself, and another one while a grown-up waits for it. Somebody may have an
// adapter at home that belongs to another phone service.
func (b *box) mayCome(string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.kept.Home == "" || time.Now().Before(b.welcome)
}

// ways lets our own telephones reach phones elsewhere. Only a call asks for it, so the server is there.
func (b *box) ways(user string) []protocol.ICEServer {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.now == nil {
		return nil
	}
	return b.now.way.local(user)
}

func (b *box) zone() *time.Location {
	if h, ok, _ := b.owner(); ok {
		return h.Loc()
	}
	return nil
}

var errNoServer = errors.New("the box has no address yet")

func (b *box) dialInside(ctx context.Context) (net.Conn, error) {
	b.mu.Lock()
	at := b.inside
	b.mu.Unlock()
	if at == "" {
		return nil, errNoServer
	}
	var d net.Dialer
	return d.DialContext(ctx, "tcp", at)
}

// greeting is what a new box says into the handset, until a family lives in it.
func (b *box) greeting() *bridge.Welcome {
	if _, ok, err := b.owner(); ok || err != nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return &bridge.Welcome{Named: b.named, Addr: b.us.Addr()}
}
