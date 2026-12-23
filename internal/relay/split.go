package relay

import (
	"bufio"
	"crypto/tls"
	"net"
	"sync"
	"time"
)

// Split shares one TLS port between the website and the relay, so that a phone
// on a network that only lets https through can still be reached. After the TLS
// handshake it looks at the first byte: a relay message starts with a byte below
// 4, a web request with a letter. Without conf, the listener does TLS itself.
// Closing web closes both.
func Split(ln net.Listener, conf *tls.Config) (web, relay net.Listener) {
	w := &half{ln: ln, in: make(chan net.Conn), closed: make(chan struct{})}
	r := &half{ln: ln, in: make(chan net.Conn), closed: make(chan struct{})}
	go func() {
		defer r.Close()
		for {
			c, err := ln.Accept()
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					continue
				}
				select {
				case <-w.closed:
				default: // out of file descriptors, usually: it passes
					time.Sleep(50 * time.Millisecond)
					continue
				}
				return
			}
			if conf != nil {
				c = tls.Server(c, conf)
			}
			go sort(c, w, r)
		}
	}()
	return w, r
}

func sort(c net.Conn, web, relay *half) {
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	b := bufio.NewReaderSize(c, 2048)
	first, err := b.Peek(1) // also does the handshake
	if err != nil {
		_ = c.Close()
		return
	}
	_ = c.SetDeadline(time.Time{})
	to := web
	if first[0] < 4 {
		to = relay
	}
	select {
	case to.in <- &peeked{c, b}:
	case <-to.closed:
		_ = c.Close()
	}
}

type peeked struct {
	net.Conn
	r *bufio.Reader
}

func (p *peeked) Read(b []byte) (int, error) { return p.r.Read(b) }

type half struct {
	ln     net.Listener
	in     chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (h *half) Accept() (net.Conn, error) {
	select {
	case c := <-h.in:
		return c, nil
	case <-h.closed:
		return nil, net.ErrClosed
	}
}

func (h *half) Close() (err error) {
	h.once.Do(func() { close(h.closed); err = h.ln.Close() })
	return err
}

func (h *half) Addr() net.Addr { return h.ln.Addr() }
