// Package listen opens a server on a local address or as its own Tailscale
// device, and provides the matching HTTP client.
package listen

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"tailscale.com/tsnet"
)

// Site is where a server answers.
type Site struct {
	URL      string // base URL
	Address  string // host name, and port if not standard
	Suffix   string // the Tailscale network's domain, or ""
	HTTP     *http.Client
	Who      func(ctx context.Context, remote string) (Peer, error)
	listener net.Listener
	close    func() error
}

// Peer is the device at the other end of a connection.
type Peer struct {
	Local  bool   // on this machine
	Login  string // who the device is signed in as, or "" for a device without a person
	Device string // its name in this tailnet, or its full name if it was shared from another one
	Node   string // its identifier, which nothing else can take over
}

// Local listens for unencrypted connections. Use it on one machine only.
func Local(address string) (*Site, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("%s is not a loopback address. Use Tailscale to reach other machines", address)
	}
	l, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	return &Site{URL: "http://" + l.Addr().String(), Address: l.Addr().String(), HTTP: &http.Client{}, listener: FullClose(l),
		Who:   func(context.Context, string) (Peer, error) { return Peer{Local: true}, nil },
		close: func() error { return nil }}, nil // the server closes the listener
}

// FullClose makes closing a TCP connection end it even if another program has
// inherited it. On macOS, ffmpeg can inherit a connection that is accepted
// while it starts, and a client would then never see its stream end.
func FullClose(l net.Listener) net.Listener { return fullClose{l} }

type fullClose struct{ net.Listener }

func (l fullClose) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if tcp, ok := c.(*net.TCPConn); ok {
		return fullCloseConn{tcp}, err
	}
	return c, err
}

type fullCloseConn struct{ *net.TCPConn }

func (c fullCloseConn) Close() error {
	_ = c.CloseWrite()
	return c.TCPConn.Close()
}

// Tailscale joins the tailnet as a device named hostname and serves HTTPS.
// The first time, it logs a link that a person must open.
func Tailscale(ctx context.Context, hostname, dir string, log *slog.Logger) (*Site, error) {
	s := &tsnet.Server{Hostname: hostname, Dir: filepath.Join(dir, "tailscale"),
		UserLogf: func(format string, args ...any) { log.Info("tailscale", "message", fmt.Sprintf(format, args...)) }}
	if _, err := s.Up(ctx); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	domains := s.CertDomains()
	if len(domains) == 0 {
		return nil, errors.Join(errors.New("HTTPS is not enabled for this tailnet"), s.Close())
	}
	name, suffix, _ := strings.Cut(domains[0], ".")
	if name != hostname {
		return nil, errors.Join(fmt.Errorf("the tailnet named this device %s because %s is taken", name, hostname), s.Close())
	}
	// Get the certificate now. A new one can take longer than a client's
	// first connection waits.
	if err := certify(ctx, s, domains[0]); err != nil {
		log.Warn("no certificate yet, so the first connections may fail", "error", err)
	}
	l, err := s.ListenTLS("tcp", ":443")
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return &Site{URL: "https://" + domains[0], Address: domains[0], Suffix: suffix, HTTP: s.HTTPClient(), listener: l, close: s.Close,
		Who: func(ctx context.Context, remote string) (Peer, error) { return who(ctx, s, suffix, remote) }}, nil
}

// who asks Tailscale whose device an address belongs to. Tailscale has already
// checked that the packets come from that device.
func who(ctx context.Context, s *tsnet.Server, suffix, remote string) (Peer, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := s.LocalClient()
	if err != nil {
		return Peer{}, err
	}
	w, err := c.WhoIs(ctx, remote)
	if err != nil {
		return Peer{}, err
	}
	p := Peer{Device: strings.TrimSuffix(strings.TrimSuffix(w.Node.Name, "."), "."+suffix), Node: string(w.Node.StableID)}
	if !w.Node.IsTagged() && w.UserProfile != nil {
		p.Login = w.UserProfile.LoginName
	}
	return p, nil
}

func certify(ctx context.Context, s *tsnet.Server, domain string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	c, err := s.LocalClient()
	if err == nil {
		_, _, err = c.CertPair(ctx, domain)
	}
	return err
}

// Serve runs until ctx ends.
func (s *Site) Serve(ctx context.Context, h http.Handler, log *slog.Logger) error {
	server := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute,
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn)}
	stop := context.AfterFunc(ctx, func() { server.Close() })
	defer stop()
	log.Info("serving", "url", s.URL)
	err := server.Serve(s.listener)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return errors.Join(err, s.close())
}
