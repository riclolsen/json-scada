package clientapp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"path"
	"sync"
	"time"

	"github.com/jlaffaye/ftp"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jstls"
)

// files of a listing whose time is asked one by one, where the listing has none
const maxTimeQueries = 500

// dialContext opens the control and data connections.
var dialContext = (&net.Dialer{Timeout: dialTimeout}).DialContext

type ftpClient struct {
	c     *ftp.ServerConn
	files jsfiles.Settings

	// life ends on abort, which gives up a connection attempt
	life context.Context
	end  context.CancelFunc

	mu      sync.Mutex
	conns   []net.Conn // control and data connections, closed by abort
	aborted bool
}

// idleConn gives up a read or write that waits too long.
type idleConn struct{ net.Conn }

func (c idleConn) Read(p []byte) (int, error) {
	_ = c.SetReadDeadline(time.Now().Add(stallTimeout))
	return c.Conn.Read(p)
}

func (c idleConn) Write(p []byte) (int, error) {
	_ = c.SetWriteDeadline(time.Now().Add(stallTimeout))
	return c.Conn.Write(p)
}

// tlsConfig verifies the server certificate against the pinned certificate of
// the connection when there is one, and against its root certificate or those
// of the system otherwise. There is no way to accept any certificate.
func tlsConfig(cfg Config, host string) (*tls.Config, error) {
	t := &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
		// some servers require the data connections to resume the session
		ClientSessionCache: tls.NewLRUClientSessionCache(8),
	}
	if cfg.LegacyAlgorithms {
		t.MinVersion = tls.VersionTLS10
	}
	var roots *x509.CertPool
	var err error
	if cfg.RootCertFile != "" {
		if roots, err = jstls.CertPool(cfg.RootCertFile); err != nil {
			return nil, err
		}
		t.RootCAs = roots
	}
	if len(cfg.PeerCertFiles) > 0 {
		pinned, err := jstls.LoadPinned(cfg.PeerCertFiles)
		if err != nil {
			return nil, err
		}
		if len(pinned) == 0 {
			return nil, errors.New("the server certificate of the connection could not be read")
		}
		t.InsecureSkipVerify = true // replaced by the verification below
		t.VerifyPeerCertificate = jstls.PeerVerifier(pinned, cfg.ChainValidate, roots,
			"the server presented no certificate", "the server certificate is not the one of the connection")
	}
	if cfg.LocalCertFile != "" {
		cert, err := tls.LoadX509KeyPair(cfg.LocalCertFile, cfg.KeyFile)
		if err != nil {
			return nil, err
		}
		t.Certificates = []tls.Certificate{cert}
	}
	return t, nil
}

func dialFTP(ctx context.Context, cfg Config, address string) (client, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	var secure *tls.Config
	if cfg.Protocol != ProtoFTP {
		if secure, err = tlsConfig(cfg, host); err != nil {
			return nil, err
		}
	}

	f := &ftpClient{files: cfg.Files}
	f.life, f.end = context.WithCancel(context.Background())
	control := true // the library dials the control connection first
	dial := func(network, addr string) (net.Conn, error) {
		raw, err := dialContext(f.life, network, addr)
		if err != nil {
			return nil, err
		}
		if !f.track(raw) {
			return nil, net.ErrClosed
		}
		var conn net.Conn = idleConn{raw}
		// the library upgrades an explicit TLS control connection itself,
		// but leaves the connections of a dial function as they are
		if cfg.Protocol == ProtoFTPSImplicit || (cfg.Protocol == ProtoFTPS && !control) {
			conn = tls.Client(conn, secure)
		}
		control = false
		return conn, nil
	}
	options := []ftp.DialOption{
		ftp.DialWithDialFunc(dial),
		ftp.DialWithLocation(cfg.Location),
		ftp.DialWithShutTimeout(stallTimeout),
	}
	switch cfg.Protocol {
	case ProtoFTPS:
		options = append(options, ftp.DialWithExplicitTLS(secure))
	case ProtoFTPSImplicit:
		options = append(options, ftp.DialWithTLS(secure))
	}

	stop := context.AfterFunc(ctx, f.abort)
	defer stop()
	if f.c, err = ftp.Dial(address, options...); err != nil {
		f.abort()
		return nil, err
	}
	user, password := cfg.Username, cfg.Password
	if user == "" {
		user, password = "anonymous", "anonymous"
	}
	if err := f.c.Login(user, password); err != nil {
		f.close()
		return nil, err
	}
	return f, nil
}

func (f *ftpClient) track(c net.Conn) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.aborted {
		c.Close()
		return false
	}
	// the control connection and the latest data connections are enough
	if len(f.conns) > 4 {
		f.conns = append(f.conns[:1], f.conns[len(f.conns)-2:]...)
	}
	f.conns = append(f.conns, c)
	return true
}

func (f *ftpClient) abort() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.aborted = true
	f.end()
	for _, c := range f.conns {
		c.Close()
	}
}

// ping gives up with abort: idleConn sets its own deadlines.
func (f *ftpClient) ping() error {
	t := time.AfterFunc(pingTimeout, f.abort)
	err := f.c.NoOp()
	if !t.Stop() {
		return errors.Join(err, errors.New("no answer to NOOP"))
	}
	return err
}

func (f *ftpClient) close() {
	_ = f.c.Quit()
	f.abort()
}

// inside refuses a path that goes through a symbolic link, as far as the
// listings of the server show them, or that is outside the folders.
func (f *ftpClient) inside(p string) error {
	list, err := steps(f.files, p)
	if err != nil {
		return err
	}
	for _, step := range list {
		parent := path.Dir(step)
		if parent == "." {
			parent = ""
		}
		entries, err := f.c.List(parent)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.Name == path.Base(step) && e.Type == ftp.EntryTypeLink {
				return errors.New("symbolic links are not followed: " + step)
			}
		}
	}
	return nil
}

func (f *ftpClient) list(dir string) ([]jsfiles.Entry, error) {
	if dir != "" {
		if err := f.inside(dir); err != nil {
			return nil, err
		}
	}
	entries, err := f.c.List(dir)
	if err != nil {
		return nil, err
	}
	precise := f.c.IsTimePreciseInList()
	query := !precise && f.c.IsGetTimeSupported()
	queries := 0
	out := make([]jsfiles.Entry, 0, len(entries))
	for _, e := range entries {
		if !safeName(e.Name) || (e.Type != ftp.EntryTypeFile && e.Type != ftp.EntryTypeFolder) {
			continue
		}
		entry := jsfiles.Entry{
			Name: e.Name, Path: entryPath(dir, e.Name),
			Size: int64(e.Size), IsDir: e.Type == ftp.EntryTypeFolder,
		}
		// times of a plain listing lack the year or the seconds and change
		// their form with age: without a better one, no time is given
		switch {
		case precise:
			entry.Time = e.Time.UTC()
		case query && !entry.IsDir && queries < maxTimeQueries:
			queries++
			if t, err := f.c.GetTime(entry.Path); err == nil {
				entry.Time = t.UTC()
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

func (f *ftpClient) read(name string, offset int64, dst io.Writer) error {
	if err := f.inside(name); err != nil {
		return err
	}
	resp, err := f.c.RetrFrom(name, uint64(offset))
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, resp)
	// Close reports whether the server sent the whole file
	return errors.Join(err, resp.Close())
}

func (f *ftpClient) write(name string, src io.Reader) error {
	tmp := tempName(name)
	if err := f.inside(name); err != nil {
		return err
	}
	err := f.c.Stor(tmp, src)
	if err == nil {
		err = f.c.Rename(tmp, name)
	}
	if err != nil {
		_ = f.c.Delete(tmp)
	}
	return err
}

func (f *ftpClient) remove(name string) error {
	if err := f.inside(name); err != nil {
		return err
	}
	return f.c.Delete(name)
}
