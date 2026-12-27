package clientapp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/ssh"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
)

// sshServer serves SFTP on the local file system, user "u" password "p".
func sshServer(t *testing.T) (address, fingerprint string, logins *int) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	logins = new(int)
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		*logins++
		if c.User() == "u" && string(p) == "p" {
			return nil, nil
		}
		return nil, errors.New("denied")
	}}
	cfg.AddHostKey(signer)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					ch, requests, err := nc.Accept()
					if err != nil {
						return
					}
					go func() {
						for r := range requests {
							r.Reply(r.Type == "subsystem", nil)
						}
					}()
					srv, err := sftp.NewServer(ch)
					if err != nil {
						return
					}
					go srv.Serve()
				}
			}()
		}
	}()
	return l.Addr().String(), ssh.FingerprintSHA256(signer.PublicKey()), logins
}

// exercise lists, reads, writes and deletes in dir, which holds r.dat.
func exercise(t *testing.T, s *Session, dir string, content []byte) {
	t.Helper()
	ctx := context.Background()
	entries, err := s.List(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	var found *jsfiles.Entry
	for i := range entries {
		if entries[i].Name == "r.dat" {
			found = &entries[i]
		}
		if !safeName(entries[i].Name) {
			t.Fatalf("unsafe name listed: %q", entries[i].Name)
		}
	}
	if found == nil || found.Size != int64(len(content)) || found.Time.IsZero() || found.IsDir {
		t.Fatalf("listing: %+v", entries)
	}
	var got bytes.Buffer
	if err := s.Read(ctx, found.Path, 0, &got); err != nil || !bytes.Equal(got.Bytes(), content) {
		t.Fatalf("read %d bytes of %d: %v", got.Len(), len(content), err)
	}
	got.Reset()
	if err := s.Read(ctx, found.Path, 10, &got); err != nil || !bytes.Equal(got.Bytes(), content[10:]) {
		t.Fatalf("resume read: %d bytes, %v", got.Len(), err)
	}
	sent := found.Path[:len(found.Path)-len("r.dat")] + "new.cfg"
	if err := s.Write(ctx, sent, strings.NewReader("sent"), 4); err != nil {
		t.Fatal(err)
	}
	got.Reset()
	if err := s.Read(ctx, sent, 0, &got); err != nil || got.String() != "sent" {
		t.Fatalf("read back %q: %v", got.String(), err)
	}
	if err := s.Delete(ctx, sent); err != nil {
		t.Fatal(err)
	}
	if err := s.Read(ctx, sent, 0, io.Discard); err == nil {
		t.Fatal("deleted file still read")
	}
	if contacted, _, _ := s.Status(); !contacted {
		t.Fatal("no contact recorded")
	}
}

func records(t *testing.T) (root, dir string, content []byte) {
	root = t.TempDir()
	dir = filepath.Join(root, "records")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content = bytes.Repeat([]byte("0123456789abcdef"), 40_000)
	if err := os.WriteFile(filepath.Join(dir, "r.dat"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, dir, content
}

func TestSFTP(t *testing.T) {
	address, fingerprint, logins := sshServer(t)
	root, dir, content := records(t)
	cfg := Config{
		Name: "t", Protocol: ProtoSFTP, Addresses: []string{"127.0.0.1:1", address},
		Username: "u", Password: "p", Files: jsfiles.Settings{Directories: []string{dir}},
	}
	ctx := context.Background()

	// no accepted key, then another key: no password may reach the server
	for _, fp := range []string{"", "SHA256:other"} {
		cfg.HostKeyFingerprint = fp
		var hostKey *HostKeyError
		_, err := (&Session{Cfg: cfg}).List(ctx, dir)
		if !errors.As(err, &hostKey) || hostKey.Presented != fingerprint || hostKey.Changed != (fp != "") {
			t.Fatalf("fingerprint %q: %v", fp, err)
		}
	}
	if *logins != 0 {
		t.Fatal("credentials were sent to a server whose key was not accepted")
	}

	cfg.HostKeyFingerprint = fingerprint
	s := &Session{Cfg: cfg}
	defer s.Close()
	exercise(t, s, dir, content)
	if *logins != 1 {
		t.Fatalf("%d sign-ins, want one session for all operations", *logins)
	}

	// links that leave the folders are neither listed nor followed
	outside := filepath.Join(root, "secret")
	os.WriteFile(outside, []byte("secret"), 0o644)
	os.Symlink(outside, filepath.Join(dir, "link"))
	os.Symlink(root, filepath.Join(dir, "up"))
	entries, err := s.List(ctx, dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("links listed: %+v %v", entries, err)
	}
	for _, p := range []string{dir + "/link", dir + "/up/secret"} {
		if err := s.Read(ctx, p, 0, io.Discard); err == nil {
			t.Fatalf("%s was read", p)
		}
		if err := s.Delete(ctx, p); err == nil {
			t.Fatalf("%s was deleted", p)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(ctx, dir+"/up"); err == nil {
		t.Fatal("a folder outside was listed")
	}
}

func certificate(t *testing.T) (tls.Certificate, string) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "ca.pem")
	os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, file
}

// ftpServer is the little of RFC 959, 3659 and 4217 the driver uses.
type ftpServer struct {
	tls      *tls.Config // nil for plain FTP
	implicit bool
	mu       sync.Mutex
	plain    []string // commands received unencrypted
}

func (f *ftpServer) serve(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go f.session(conn)
		}
	}()
	return l.Addr().String()
}

func (f *ftpServer) session(conn net.Conn) {
	defer func() { conn.Close() }()
	secure := false
	if f.implicit {
		conn, secure = tls.Server(conn, f.tls), true
	}
	r := bufio.NewReader(conn)
	say := func(format string, a ...any) { fmt.Fprintf(conn, format+"\r\n", a...) }
	say("220 ready")
	var passive net.Listener
	var offset int64
	var from string
	data := func(do func(c net.Conn) error) {
		say("150 open")
		c, err := passive.Accept()
		if err != nil {
			return
		}
		if secure {
			c = tls.Server(c, f.tls)
		}
		err = do(c)
		c.Close()
		passive.Close()
		if err != nil {
			say("451 %v", err)
			return
		}
		say("226 done")
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		command, arg, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		if !secure {
			f.mu.Lock()
			f.plain = append(f.plain, command)
			f.mu.Unlock()
		}
		switch command {
		case "AUTH":
			say("234 go")
			conn, secure = tls.Server(conn, f.tls), true
			r = bufio.NewReader(conn)
		case "USER":
			say("331 password")
		case "PASS":
			if arg == "p" {
				say("230 in")
			} else {
				say("530 no")
			}
		case "FEAT":
			say("211-features\r\n MLST type*;size*;modify*;\r\n MDTM\r\n211 end")
		case "TYPE", "PBSZ", "PROT", "OPTS", "NOOP":
			say("200 ok")
		case "EPSV":
			passive, _ = net.Listen("tcp", "127.0.0.1:0")
			say("229 ok (|||%d|)", passive.Addr().(*net.TCPAddr).Port)
		case "MLSD":
			data(func(c net.Conn) error {
				list, err := os.ReadDir(arg)
				for _, e := range list {
					i, _ := e.Info()
					kind := "file"
					if e.IsDir() {
						kind = "dir"
					}
					fmt.Fprintf(c, "type=%s;size=%d;modify=%s; %s\r\n", kind, i.Size(),
						i.ModTime().UTC().Format("20060102150405"), e.Name())
				}
				// a hostile listing
				fmt.Fprintf(c, "type=file;size=1;modify=20260101000000; ../../etc/passwd\r\n")
				return err
			})
		case "REST":
			fmt.Sscan(arg, &offset)
			say("350 ok")
		case "RETR":
			file, err := os.Open(arg)
			if err != nil {
				passive.Close()
				say("550 %v", err)
				continue
			}
			data(func(c net.Conn) error {
				file.Seek(offset, io.SeekStart)
				offset = 0
				_, err := io.Copy(c, file)
				return err
			})
			file.Close()
		case "STOR":
			data(func(c net.Conn) error {
				b, err := io.ReadAll(c)
				if err != nil {
					return err
				}
				return os.WriteFile(arg, b, 0o644)
			})
		case "RNFR":
			from = arg
			say("350 ok")
		case "RNTO":
			if os.Rename(from, arg) != nil {
				say("550 no")
				continue
			}
			say("250 ok")
		case "DELE":
			if os.Remove(arg) != nil {
				say("550 no")
				continue
			}
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("502 not implemented")
		}
	}
}

func TestFTPAndFTPS(t *testing.T) {
	cert, ca := certificate(t)
	_, otherCA := certificate(t)
	for _, protocol := range []string{ProtoFTP, ProtoFTPS, ProtoFTPSImplicit} {
		t.Run(protocol, func(t *testing.T) {
			_, dir, content := records(t)
			server := &ftpServer{implicit: protocol == ProtoFTPSImplicit}
			if protocol != ProtoFTP {
				server.tls = &tls.Config{Certificates: []tls.Certificate{cert}}
			}
			cfg := ParseConfig(bson.M{
				"name": "t", "username": "u", "password": "p", "ipAddresses": bson.A{server.serve(t)},
				"rootCertFilePath": ca, "fileTransfer": bson.M{"enabled": true, "protocol": protocol},
			})
			s := &Session{Cfg: cfg}
			defer s.Close()
			exercise(t, s, dir, content)

			if protocol == ProtoFTP {
				return
			}
			server.mu.Lock()
			for _, c := range server.plain {
				if c != "AUTH" {
					t.Errorf("%s sent unencrypted", c)
				}
			}
			server.mu.Unlock()

			// a certificate of another authority, and another pinned one
			cfg.RootCertFile = otherCA
			if _, err := (&Session{Cfg: cfg}).List(context.Background(), dir); err == nil {
				t.Fatal("unknown authority accepted")
			}
			cfg.RootCertFile, cfg.PeerCertFiles = ca, []string{otherCA}
			if _, err := (&Session{Cfg: cfg}).List(context.Background(), dir); err == nil {
				t.Fatal("certificate other than the pinned one accepted")
			}
			cfg.PeerCertFiles = []string{ca}
			pinned := &Session{Cfg: cfg}
			defer pinned.Close()
			if _, err := pinned.List(context.Background(), dir); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// a cancelled operation returns at once, even while the device says nothing
func TestCancelSilentServer(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, protocol := range []string{ProtoSFTP, ProtoFTP} {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		s := &Session{Cfg: Config{Protocol: protocol, Addresses: []string{l.Addr().String()}}}
		start := time.Now()
		if _, err := s.List(ctx, ""); err == nil {
			t.Fatal("no error")
		}
		if time.Since(start) > 3*time.Second {
			t.Fatalf("%s: cancel took %s", protocol, time.Since(start))
		}
		if contacted, _, _ := s.Status(); contacted {
			t.Fatal("a cancelled operation must not set the status")
		}
	}
}
