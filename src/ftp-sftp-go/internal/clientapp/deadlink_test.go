package clientapp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// deadLinkServer signs a client in and answers NOOP. The first connection goes
// silent without closing, as when a link is cut: after RETR, which it answers
// with reply when there is one, or after CUT. Later connections stay healthy
// and have no file.
func deadLinkServer(t *testing.T, reply string) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	session := func(c net.Conn, first bool) {
		defer c.Close()
		say := func(s string) { fmt.Fprint(c, s+"\r\n") }
		say("220 ready")
		var passive net.Listener
		defer func() {
			if passive != nil {
				passive.Close()
			}
		}()
		in := bufio.NewScanner(c)
		for in.Scan() {
			command, _, _ := strings.Cut(in.Text(), " ")
			switch command {
			case "USER":
				say("331 password")
			case "PASS":
				say("230 in")
			case "EPSV":
				if passive, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
					return
				}
				say(fmt.Sprintf("229 ok (|||%d|)", passive.Addr().(*net.TCPAddr).Port))
			case "RETR", "CUT":
				if !first {
					say("550 no such file")
					continue
				}
				if command == "RETR" && reply != "" {
					say(reply)
				}
				io.Copy(io.Discard, c) // silent from now on
				return
			default:
				say("200 ok")
			}
		}
	}
	go func() {
		for first := true; ; first = false {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go session(c, first)
		}
	}()
	return l.Addr().String()
}

func ftpSession(address string) *Session {
	return &Session{Cfg: Config{Protocol: ProtoFTP, Addresses: []string{address}}}
}

// openThenCut leaves s with an open session whose link is then cut.
func openThenCut(t *testing.T, s *Session) {
	t.Helper()
	cli, err := s.dial(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.cli = cli
	f := cli.(*ftpClient)
	if err := f.ping(); err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(f.conns[0], "CUT\r\n")
}

// cancelledRead reads with a context of 200 ms and fails when the context is
// not obeyed.
func cancelledRead(t *testing.T, s *Session) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := s.Read(ctx, "r.dat", 0, io.Discard)
	if d := time.Since(start); d > 3*time.Second || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("returned after %s: %v", d, err)
	}
	if s.cli != nil {
		t.Fatal("the dead session was kept")
	}
}

func TestCancelOnDeadLink(t *testing.T) {
	t.Run("check before the operation", func(t *testing.T) {
		s := ftpSession(deadLinkServer(t, ""))
		openThenCut(t, s)
		cancelledRead(t, s)
	})
	t.Run("check after an error", func(t *testing.T) {
		cancelledRead(t, ftpSession(deadLinkServer(t, "550 no such file")))
	})
}

func TestDeadSessionIsReplaced(t *testing.T) {
	defer func(d time.Duration) { pingTimeout = d }(pingTimeout)
	pingTimeout = 200 * time.Millisecond
	s := ftpSession(deadLinkServer(t, ""))
	defer s.Close()
	openThenCut(t, s)
	start := time.Now()
	err := s.Read(context.Background(), "r.dat", 0, io.Discard)
	// the answer of a new session
	if d := time.Since(start); d > 3*time.Second || err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Fatalf("returned after %s: %v", d, err)
	}
}

func TestCancelWhileConnecting(t *testing.T) {
	dial := dialContext
	defer func() { dialContext = dial }()
	// the first connection is the control one, the second is for data
	for name, hangs := range map[string]int32{"control connection": 1, "data connection": 2} {
		t.Run(name, func(t *testing.T) {
			var dials atomic.Int32
			dialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				if dials.Add(1) != hangs {
					return dial(ctx, network, address)
				}
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(5 * time.Second):
					return nil, errors.New("the attempt was not cancelled")
				}
			}
			cancelledRead(t, ftpSession(deadLinkServer(t, "")))
		})
	}
}
