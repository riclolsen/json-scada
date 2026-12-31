package clientapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

// client is a signed in connection to a device. abort may be called from
// another goroutine and makes the running call return.
type client interface {
	ping() error
	list(dir string) ([]jsfiles.Entry, error)
	read(name string, offset int64, dst io.Writer) error
	write(name string, src io.Reader) error
	remove(name string) error
	close()
	abort()
}

var (
	// devices often accept only one or two sessions
	idleTimeout = 30 * time.Second
	// an operation that moves nothing for this long is given up
	stallTimeout = 60 * time.Second
	// a session that does not answer a check in this time is given up
	pingTimeout = 10 * time.Second
)

// Session is the file service of one connection: it connects when there is
// work and disconnects when idle. It implements jsfiles.Remote.
type Session struct {
	Cfg Config
	// Report receives the failures to connect, for the security events.
	Report func(err error, address string)

	mu   sync.Mutex // one operation at a time
	cli  client
	idle *time.Timer
	use  int // counts the operations, so that a late timer does nothing

	state     sync.Mutex
	contacted bool
	lastOK    bool
	lastError string
}

var _ jsfiles.Remote = (*Session)(nil)

// Capabilities are those of the protocols; a device may still refuse.
func (s *Session) Capabilities() jsfiles.Caps {
	return jsfiles.Caps{List: true, Read: true, Delete: true, Write: true, Resume: true}
}

// Status tells whether the device was contacted and how the last contact went.
func (s *Session) Status() (contacted, ok bool, lastError string) {
	s.state.Lock()
	defer s.state.Unlock()
	return s.contacted, s.lastOK, s.lastError
}

func (s *Session) setStatus(err error) {
	s.state.Lock()
	defer s.state.Unlock()
	s.contacted, s.lastOK, s.lastError = true, err == nil, ""
	if err != nil {
		s.lastError = err.Error()
	}
}

func (s *Session) dial(ctx context.Context) (client, error) {
	if len(s.Cfg.Addresses) == 0 {
		return nil, errors.New("the connection has no address")
	}
	var failures []error
	for _, address := range s.Cfg.Addresses {
		var cli client
		var err error
		if s.Cfg.Protocol == ProtoSFTP {
			cli, err = dialSFTP(ctx, s.Cfg, address)
		} else {
			cli, err = dialFTP(ctx, s.Cfg, address)
		}
		if err == nil {
			jslog.Log(jslog.LevelDetailed, "%s - Connected to %s", s.Cfg.Name, address)
			return cli, nil
		}
		if s.Report != nil && ctx.Err() == nil {
			s.Report(err, address)
		}
		failures = append(failures, fmt.Errorf("%s: %w", address, err))
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(failures...)
}

// do runs one operation on the connection, opening it when needed. progress
// restarts the stall timer.
func (s *Session) do(ctx context.Context, f func(c client, progress func()) error) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.use++
	if s.idle != nil {
		s.idle.Stop()
	}
	defer func() {
		// a transfer cancelled by the caller says nothing about the device
		if ctx.Err() == nil {
			s.setStatus(err)
		} else {
			err = ctx.Err()
		}
	}()
	if s.cli != nil {
		// the check of an open session is cancelled like the operation
		stop := context.AfterFunc(ctx, s.cli.abort)
		pingErr := s.cli.ping()
		if !stop() || pingErr != nil {
			s.drop()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if s.cli == nil {
		if s.cli, err = s.dial(ctx); err != nil {
			return err
		}
	}
	cli := s.cli
	stop := context.AfterFunc(ctx, cli.abort)
	stall := time.AfterFunc(stallTimeout, cli.abort)
	err = f(cli, func() { stall.Reset(stallTimeout) })
	// after an error, is the session still usable? Cancelled like the operation
	lost := err != nil && cli.ping() != nil
	aborted := !stall.Stop()
	aborted = !stop() || aborted
	if aborted || lost {
		if aborted && ctx.Err() == nil && err != nil {
			err = fmt.Errorf("no data for %s: %w", stallTimeout, err)
		}
		s.drop()
		return err
	}
	use := s.use
	s.idle = time.AfterFunc(idleTimeout, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.use == use {
			s.drop()
		}
	})
	return err
}

func (s *Session) drop() {
	if s.cli != nil {
		s.cli.close()
		s.cli = nil
	}
}

// Close disconnects.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idle != nil {
		s.idle.Stop()
	}
	s.drop()
}

type progressWriter struct {
	io.Writer
	progress func()
}

func (w progressWriter) Write(p []byte) (int, error) {
	w.progress()
	return w.Writer.Write(p)
}

type progressReader struct {
	io.Reader
	progress func()
}

func (r progressReader) Read(p []byte) (int, error) {
	r.progress()
	return r.Reader.Read(p)
}

// safeName tells whether a name given by a device is a plain file name. A
// device must not be able to point outside the folder that was listed.
func safeName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00\r\n")
}

// entryPath is the path of a listed file, as the other operations take it.
func entryPath(dir, name string) string {
	if dir == "" {
		return name
	}
	return path.Join(dir, name)
}

// List implements jsfiles.Remote. Symbolic links are not listed.
func (s *Session) List(ctx context.Context, dir string) (entries []jsfiles.Entry, err error) {
	err = s.do(ctx, func(c client, _ func()) error {
		entries, err = c.list(dir)
		return err
	})
	return entries, err
}

// Read implements jsfiles.Remote.
func (s *Session) Read(ctx context.Context, name string, offset int64, dst io.Writer) error {
	return s.do(ctx, func(c client, progress func()) error {
		return c.read(name, offset, progressWriter{dst, progress})
	})
}

// Write implements jsfiles.Remote: the file is written under a temporary name
// and renamed, so that nobody reads half of it.
func (s *Session) Write(ctx context.Context, name string, src io.Reader, _ int64) error {
	return s.do(ctx, func(c client, progress func()) error {
		return c.write(name, progressReader{src, progress})
	})
}

// Delete implements jsfiles.Remote.
func (s *Session) Delete(ctx context.Context, name string) error {
	return s.do(ctx, func(c client, _ func()) error { return c.remove(name) })
}

// steps gives, for a path below a folder of the connection, each path from
// that folder down to it. None of them may be a symbolic link: links could
// lead outside. The folders themselves are the administrator's choice.
func steps(files jsfiles.Settings, p string) ([]string, error) {
	if len(files.Directories) == 0 {
		return nil, nil
	}
	clean := path.Clean(p)
	parts := strings.Split(strings.Trim(clean, "/"), "/")
	for _, d := range files.Directories {
		dir := strings.Trim(path.Clean(strings.ReplaceAll(d, "\\", "/")), "/")
		n := 0
		if dir != "" && dir != "." {
			folder := strings.Split(dir, "/")
			if len(parts) < len(folder) || !slices.Equal(parts[:len(folder)], folder) {
				continue
			}
			n = len(folder)
		}
		var out []string
		for i := n; i < len(parts); i++ {
			step := strings.Join(parts[:i+1], "/")
			if path.IsAbs(clean) {
				step = "/" + step
			}
			out = append(out, step)
		}
		return out, nil
	}
	return nil, errors.New("the path is outside the folders of the connection: " + p)
}

// tempName is where a file is written before it is renamed.
func tempName(name string) string { return name + ".jstmp" }
