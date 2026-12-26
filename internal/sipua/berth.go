package sipua

import (
	"cmp"
	"context"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emiago/sipgo/sip"
)

// A name can stand for many servers: big calling services have five and more.
// Only the one where we signed in has asked for the password, knows where we are,
// and gets through the router here. So everything goes to the same one, for as
// long as it answers and the name still stands for it.
type berth struct {
	at     string   // the address we stay with, with its port
	silent []string // the ones that haven't answered since one last did
}

// Settle chooses the server for an account. silent says that the one it has
// doesn't answer. others is true when there are more to try after this one.
func (e *Endpoint) Settle(ctx context.Context, a *Account, silent bool) (others bool) {
	name := withPort(cmp.Or(a.Proxy, a.Server), a.transport())
	all := Servers(ctx, cmp.Or(a.Proxy, a.Server), a.transport())
	e.mu.Lock()
	defer e.mu.Unlock()
	b := e.berths[name]
	if b == nil {
		b = &berth{}
		e.berths[name] = b
	}
	if !silent {
		b.silent = nil
	} else if b.at != "" {
		b.silent = append(b.silent, b.at)
	}
	if len(all) == 0 { // nobody can say now where it is
		return false
	}
	left := slices.DeleteFunc(slices.Clone(all), func(s string) bool { return slices.Contains(b.silent, s) })
	if len(left) == 0 { // all of them once more
		b.at, b.silent, left = "", nil, all
	}
	if !slices.Contains(left, b.at) {
		b.at = left[0]
	}
	return len(left) > 1
}

// steady gives a request that goes to a name the server that stands for it.
func (e *Endpoint) steady(r *sip.Request) {
	to := withPort(r.Destination(), r.Transport())
	host, port, err := net.SplitHostPort(to)
	if err != nil || net.ParseIP(host) != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if b := e.berths[to]; b != nil && b.at != "" {
		r.SetDestination(b.at)
		return
	}
	for name, b := range e.berths { // another port of the same server
		if h, _, _ := net.SplitHostPort(name); h == host && b.at != "" {
			ip, _, _ := net.SplitHostPort(b.at)
			r.SetDestination(net.JoinHostPort(ip, port))
			return
		}
	}
}

// certName is the name that the certificate of the server at an address must have.
func (e *Endpoint) certName(r *sip.Request) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	for name, b := range e.berths {
		if b.at == r.Destination() {
			h, _, _ := net.SplitHostPort(name)
			return h
		}
	}
	return ""
}

func withPort(server, transport string) string {
	if h, p, err := net.SplitHostPort(server); err == nil {
		return net.JoinHostPort(strings.ToLower(h), p)
	}
	return net.JoinHostPort(strings.ToLower(strings.Trim(server, "[]")), strconv.Itoa(sip.DefaultPort(transport)))
}

// Servers finds the addresses behind the name of a server, with their ports. A
// calling service lists its servers in SRV records, often with another port than
// 5060, where some home routers change what we send. Not everybody has these
// records or keeps them right, so every other address is one of the name itself.
func Servers(ctx context.Context, server, transport string) (all []string) {
	host, port, err := net.SplitHostPort(withPort(server, transport))
	if err != nil {
		return nil
	}
	if net.ParseIP(host) != nil {
		return []string{net.JoinHostPort(host, port)}
	}
	find := func(ctx context.Context, name, port string) (l []string) {
		ips, _ := net.DefaultResolver.LookupIP(ctx, "ip4", name)
		for _, ip := range ips {
			l = append(l, net.JoinHostPort(ip.String(), port))
		}
		return l
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	plain := find(ctx, host, port)
	var listed []string
	if _, _, err := net.SplitHostPort(server); err != nil { // a port in the settings wins
		service, proto := "sip", strings.ToLower(transport)
		if proto == "tls" {
			service, proto = "sips", "tcp"
		}
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		_, records, _ := net.DefaultResolver.LookupSRV(ctx, service, proto, host)
		for _, r := range records {
			listed = append(listed, find(ctx, r.Target, strconv.Itoa(int(r.Port)))...)
		}
	}
	for i := range max(len(listed), len(plain)) {
		all = append(all, listed[min(i, len(listed)):min(i+1, len(listed))]...)
		all = append(all, plain[min(i, len(plain)):min(i+1, len(plain))]...)
	}
	seen := map[string]bool{}
	return slices.DeleteFunc(all, func(s string) bool { was := seen[s]; seen[s] = true; return was })
}
