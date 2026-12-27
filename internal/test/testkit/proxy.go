package testkit

import (
	"io"
	"net"
	"sync"
	"testing"
)

// Proxy stands between a client and a shared container, so one test can cut the connection without
// disturbing the others. It starts closed.
type Proxy struct {
	Addr   string
	target string
	mu     sync.Mutex
	stall  sync.RWMutex // held for writing while nothing may pass
	listen net.Listener
	conns  []net.Conn
}

func NewProxy(t testing.TB, target string) *Proxy {
	t.Helper()
	reserved, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &Proxy{Addr: reserved.Addr().String(), target: target}
	_ = reserved.Close()
	t.Cleanup(p.Close)
	return p
}

// Open starts accepting connections on Addr.
func (p *Proxy) Open(t testing.TB) {
	t.Helper()
	listener, err := net.Listen("tcp", p.Addr)
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.listen = listener
	p.mu.Unlock()
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", p.target)
			if err != nil {
				_ = client.Close()
				continue
			}
			p.mu.Lock()
			p.conns = append(p.conns, client, server)
			p.mu.Unlock()
			go p.pipe(client, server)
			go p.pipe(server, client)
		}
	}()
}

func (p *Proxy) pipe(to, from net.Conn) {
	_, _ = io.Copy(stallingWriter{p, to}, from)
	_ = to.Close()
	_ = from.Close()
}

type stallingWriter struct {
	proxy *Proxy
	to    io.Writer
}

func (w stallingWriter) Write(b []byte) (int, error) {
	w.proxy.stall.RLock()
	defer w.proxy.stall.RUnlock()
	return w.to.Write(b)
}

// Stall lets connections open but nothing through, like a server that hangs, until resume.
func (p *Proxy) Stall() (resume func()) {
	p.stall.Lock()
	return p.stall.Unlock
}

// Close refuses new connections and cuts the open ones, like a stopped server.
func (p *Proxy) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.listen != nil {
		_ = p.listen.Close()
		p.listen = nil
	}
	for _, c := range p.conns {
		_ = c.Close()
	}
	p.conns = nil
}
