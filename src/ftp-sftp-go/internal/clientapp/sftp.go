package clientapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
)

const (
	dialTimeout      = 10 * time.Second
	handshakeTimeout = 20 * time.Second
)

// HostKeyError is a server key that was not accepted. No credentials were sent.
type HostKeyError struct {
	Presented string
	Changed   bool // a fingerprint was configured and this is another one
}

func (e *HostKeyError) Error() string {
	if e.Changed {
		return "the host key of the server changed; it now presents " + e.Presented
	}
	return "no host key is accepted yet; the server presents " + e.Presented +
		": set it as the host key fingerprint of the connection after checking it"
}

type sftpClient struct {
	conn  net.Conn
	ssh   *ssh.Client
	sc    *sftp.Client
	files jsfiles.Settings // the folders of the connection
}

func sshConfig(cfg Config) (*ssh.ClientConfig, error) {
	var auth []ssh.AuthMethod
	if cfg.KeyFile != "" {
		pem, err := os.ReadFile(cfg.KeyFile)
		if err != nil {
			return nil, err
		}
		var signer ssh.Signer
		if cfg.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(pem, []byte(cfg.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(pem)
		}
		if err != nil {
			return nil, fmt.Errorf("private key: %w", err)
		}
		auth = append(auth, ssh.PublicKeys(signer))
	}
	if cfg.Password != "" {
		auth = append(auth, ssh.Password(cfg.Password),
			ssh.KeyboardInteractive(func(_, _ string, questions []string, echos []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					if !echos[i] {
						answers[i] = cfg.Password
					}
				}
				return answers, nil
			}))
	}
	c := &ssh.ClientConfig{
		User: cfg.Username,
		Auth: auth,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fp := ssh.FingerprintSHA256(key)
			if fp != cfg.HostKeyFingerprint {
				return &HostKeyError{Presented: fp, Changed: cfg.HostKeyFingerprint != ""}
			}
			return nil
		},
	}
	if cfg.LegacyAlgorithms {
		ok, weak := ssh.SupportedAlgorithms(), ssh.InsecureAlgorithms()
		c.KeyExchanges = slices.Concat(ok.KeyExchanges, weak.KeyExchanges)
		c.Ciphers = slices.Concat(ok.Ciphers, weak.Ciphers)
		c.MACs = slices.Concat(ok.MACs, weak.MACs)
		c.HostKeyAlgorithms = slices.Concat(ok.HostKeys, weak.HostKeys)
	}
	return c, nil
}

func dialSFTP(ctx context.Context, cfg Config, address string) (client, error) {
	config, err := sshConfig(cfg)
	if err != nil {
		return nil, err
	}
	conn, err := (&net.Dialer{Timeout: dialTimeout}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(handshakeTimeout))
	cc, chans, reqs, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		conn.Close()
		return nil, err
	}
	sshClient := ssh.NewClient(cc, chans, reqs)
	sc, err := sftp.NewClient(sshClient)
	if err != nil {
		sshClient.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return &sftpClient{conn: conn, ssh: sshClient, sc: sc, files: cfg.Files}, nil
}

func (c *sftpClient) ping() error {
	_ = c.conn.SetDeadline(time.Now().Add(pingTimeout))
	defer c.conn.SetDeadline(time.Time{})
	_, err := c.sc.Getwd()
	return err
}

func (c *sftpClient) abort() { c.conn.Close() }

func (c *sftpClient) close() {
	_ = c.conn.SetDeadline(time.Now().Add(2 * time.Second))
	c.sc.Close()
	c.ssh.Close()
}

func (c *sftpClient) list(dir string) ([]jsfiles.Entry, error) {
	where := dir
	if where == "" {
		where = "."
	} else if err := c.inside(dir); err != nil {
		return nil, err
	}
	infos, err := c.sc.ReadDir(where)
	if err != nil {
		return nil, err
	}
	out := make([]jsfiles.Entry, 0, len(infos))
	for _, fi := range infos {
		if !safeName(fi.Name()) || !(fi.IsDir() || fi.Mode().IsRegular()) {
			continue
		}
		out = append(out, jsfiles.Entry{
			Name: fi.Name(), Path: entryPath(dir, fi.Name()),
			Size: fi.Size(), Time: fi.ModTime().UTC(), IsDir: fi.IsDir(),
		})
	}
	return out, nil
}

// inside refuses a path that goes through a symbolic link, or that is outside
// the folders of the connection.
func (c *sftpClient) inside(p string) error {
	list, err := steps(c.files, p)
	if err != nil {
		return err
	}
	for _, step := range list {
		fi, err := c.sc.Lstat(step)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return errors.New("symbolic links are not followed: " + step)
		}
	}
	return nil
}

// plain refuses what inside refuses, and anything but a regular file.
func (c *sftpClient) plain(name string) error {
	if err := c.inside(name); err != nil {
		return err
	}
	fi, err := c.sc.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return errors.New("not a regular file: " + name)
	}
	return nil
}

func (c *sftpClient) read(name string, offset int64, dst io.Writer) error {
	if err := c.plain(name); err != nil {
		return err
	}
	f, err := c.sc.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
	}
	_, err = io.Copy(dst, f)
	return err
}

func (c *sftpClient) write(name string, src io.Reader) error {
	tmp := tempName(name)
	if err := errors.Join(c.plain(name), c.plain(tmp)); err != nil {
		return err
	}
	f, err := c.sc.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, src)
	err = errors.Join(err, f.Close())
	if err == nil {
		if _, ok := c.sc.HasExtension("posix-rename@openssh.com"); ok {
			err = c.sc.PosixRename(tmp, name)
		} else {
			err = c.sc.Rename(tmp, name)
		}
	}
	if err != nil {
		_ = c.sc.Remove(tmp)
	}
	return err
}

func (c *sftpClient) remove(name string) error {
	if err := c.plain(name); err != nil {
		return err
	}
	return c.sc.Remove(name)
}
