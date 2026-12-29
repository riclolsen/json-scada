/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package child runs the stock telegraf executable: version and configuration
// checks, one supervised process with redacted logs, and its cleanup.
package child

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MinVersion is the oldest supported Telegraf.
var MinVersion = [3]int{1, 40, 0}

const (
	// stopGrace is how long a process has to end by itself. A request that
	// is waiting for an answer delays it by about twice its timeout.
	stopGrace = 12 * time.Second
	// checkTimeout bounds the version and configuration checks.
	checkTimeout = 30 * time.Second
	maxLine      = 4 << 10
	// MaxFailures in failureWindow pause the restarts.
	MaxFailures   = 5
	failureWindow = 5 * time.Minute
	maxBackoff    = time.Minute
)

// ErrForce as the cause of a cancelled context kills the process at once, for
// a lost ownership.
var ErrForce = errors.New("stop at once")

// defaultPaths are where telegraf is looked for, in order: next to the
// manager, then where the installers of this system put it.
func defaultPaths(goos, dir string) []string {
	if goos == "windows" {
		return []string{filepath.Join(dir, "telegraf.exe"),
			filepath.Join(dir, "..", "platform-windows", "telegraf-runtime", "telegraf.exe")}
	}
	return []string{filepath.Join(dir, "telegraf"), "/usr/bin/telegraf"}
}

// Executable is the telegraf of this host: path when set, otherwise the first
// of the default places that has it. Nothing is searched in PATH.
func Executable(path string) (string, error) {
	if path == "" {
		self, err := os.Executable()
		if err != nil {
			return "", err
		}
		places := defaultPaths(runtime.GOOS, filepath.Dir(self))
		path = places[0]
		for _, p := range places {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				path = p
				break
			}
		}
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("the path of telegraf must be absolute: %q", path)
	}
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return "", fmt.Errorf("%q is a directory", path)
	}
	return path, nil
}

var versionText = regexp.MustCompile(`Telegraf (\d+)\.(\d+)\.(\d+)`)

// ParseVersion reads the output of "telegraf --version" and refuses versions
// older than MinVersion.
func ParseVersion(out string) (string, error) {
	m := versionText.FindStringSubmatch(out)
	if m == nil {
		return "", errors.New("the version of telegraf is not recognized")
	}
	text := m[1] + "." + m[2] + "." + m[3]
	for i, min := range MinVersion {
		n, _ := strconv.Atoi(m[i+1])
		if n > min {
			break
		}
		if n < min {
			return text, fmt.Errorf("telegraf %s is older than %d.%d.%d", text, MinVersion[0], MinVersion[1], MinVersion[2])
		}
	}
	return text, nil
}

// Version checks the version of the executable.
func Version(ctx context.Context, bin string) (string, error) {
	out, err := run(ctx, bin, nil, "--version")
	if err != nil {
		return "", err
	}
	return ParseVersion(out)
}

// BaseEnv is the little of this process's environment a child needs.
func BaseEnv() []string {
	var env []string
	for _, k := range []string{"PATH", "HOME", "SystemRoot", "TEMP", "TMP", "ProgramData"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func run(ctx context.Context, bin string, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(BaseEnv(), env...)
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%w: %s", err, lastLines(string(out), 3))
	}
	return string(out), nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	s = strings.Join(lines, " | ")
	return s[:min(len(s), maxLine)]
}

// Launch is what one start of the process needs.
type Launch struct {
	Config []byte
	Env    []string // tokens; each must be referenced and not empty
	Secret []string // values removed from the logs
}

// Redactor replaces the secret values in a text, the longest first.
func Redactor(secret []string) *strings.Replacer {
	secret = slices.SortedFunc(slices.Values(secret), func(a, b string) int { return len(b) - len(a) })
	var pairs []string
	for _, v := range secret {
		if v != "" {
			pairs = append(pairs, v, "***")
		}
	}
	return strings.NewReplacer(pairs...)
}

// Files is a private directory with the configuration of one launch.
type Files struct {
	Dir, Config string
}

// WriteConfig writes a configuration into a new directory below base, readable
// by the owner only. The caller removes Dir.
func WriteConfig(base string, config []byte) (Files, error) {
	dir, err := os.MkdirTemp(base, "launch-*")
	if err != nil {
		return Files{}, err
	}
	f := Files{Dir: dir, Config: filepath.Join(dir, "telegraf.conf")}
	err = os.WriteFile(f.Config+".tmp", config, 0o600)
	if err == nil {
		err = os.Rename(f.Config+".tmp", f.Config)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return Files{}, err
	}
	return f, nil
}

// Check has telegraf validate a configuration file. It does not tell whether
// devices can be reached.
func Check(ctx context.Context, bin, config string, env []string) error {
	for _, kv := range env {
		if _, v, ok := strings.Cut(kv, "="); !ok || v == "" {
			// an unset variable is sent as its name, without an error
			return errors.New("an environment variable of the configuration is empty")
		}
	}
	_, err := run(ctx, bin, env, "config", "check", "--strict-env-handling", "--config", config)
	return err
}

// maxErrorLines bounds what Once reports.
const maxErrorLines = 20

// Run gives what a command of telegraf prints that needs no configuration.
func Run(ctx context.Context, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = BaseEnv()
	cmd.WaitDelay = time.Second
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, lastLines(stderr.String(), 3))
	}
	return string(out), nil
}

// Once runs a configuration for a single collection and returns the error
// lines of the process, secrets removed. The exit code says nothing about the
// collection: telegraf ends well when a device cannot be reached.
func Once(ctx context.Context, bin, base string, config []byte, env, secret []string, args ...string) ([]string, error) {
	files, err := WriteConfig(base, config)
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(files.Dir) }()
	redact := Redactor(secret)
	if err := Check(ctx, bin, files.Config, env); err != nil {
		return nil, errors.New("configuration refused: " + redact.Replace(err.Error()))
	}
	cmd := exec.Command(bin, append([]string{"--once", "--strict-env-handling", "--config", files.Config}, args...)...)
	cmd.Env = append(BaseEnv(), env...)
	cmd.Dir = files.Dir
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	cmd.Stdout, cmd.Stderr = w, w
	prepare(cmd)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err = cmd.Start()
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	release, err := attach(cmd)
	_ = w.Close()
	if err != nil {
		kill(cmd)
		_ = cmd.Wait()
		return nil, err
	}
	defer release()

	lines := []string{}
	logged := make(chan struct{})
	go func() {
		defer close(logged)
		readLines(r, func(line string) {
			if strings.Contains(line, " E! ") && len(lines) < maxErrorLines {
				lines = append(lines, redact.Replace(line))
			}
		})
	}()
	ended := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-ended:
		case <-ctx.Done():
			kill(cmd)
		}
	}()
	err = cmd.Wait()
	close(ended)
	<-stopped
	_ = r.SetReadDeadline(time.Now().Add(time.Second))
	<-logged
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		lines = append(lines, "the collection did not end in time")
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil && len(lines) == 0:
		return nil, fmt.Errorf("telegraf: %w", err)
	}
	return lines, nil
}

// Supervisor keeps one telegraf running.
type Supervisor struct {
	Binary   string
	StateDir string
	// Prepare gives the configuration and tokens of a new launch.
	Prepare func() (Launch, error)
	// Log takes the lines of the process and the reports of the supervisor.
	Log func(line string)
	// State, when set, is told when the process starts and ends.
	State func(running bool, restarts int, err error)
}

// Run keeps the process running until ctx ends. It gives up after MaxFailures
// failures in a short time and returns the last error.
func (s *Supervisor) Run(ctx context.Context) error {
	var failures []time.Time
	restarts := 0
	backoff := time.Second
	for {
		started := time.Now()
		err := s.once(ctx, restarts)
		if ctx.Err() != nil {
			return nil
		}
		s.state(false, restarts, err)
		now := time.Now()
		if now.Sub(started) > failureWindow {
			failures, backoff = nil, time.Second
		}
		failures = append(failures, now)
		for now.Sub(failures[0]) > failureWindow {
			failures = failures[1:]
		}
		if len(failures) >= MaxFailures {
			return fmt.Errorf("telegraf failed %d times in a short time: %w", len(failures), err)
		}
		pause := backoff + rand.N(backoff/2)
		s.Log(fmt.Sprintf("telegraf ended (%v), starting again in %s", err, pause.Round(time.Millisecond)))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(pause):
		}
		backoff = min(2*backoff, maxBackoff)
		restarts++
	}
}

func (s *Supervisor) state(running bool, restarts int, err error) {
	if s.State != nil {
		s.State(running, restarts, err)
	}
}

// once runs the process until it ends.
func (s *Supervisor) once(ctx context.Context, restarts int) error {
	launch, err := s.Prepare()
	if err != nil {
		return err
	}
	files, err := WriteConfig(s.StateDir, launch.Config)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(files.Dir) }()
	if err := Check(ctx, s.Binary, files.Config, launch.Env); err != nil {
		return fmt.Errorf("configuration refused: %w", err)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	redact := Redactor(launch.Secret)

	cmd := exec.Command(s.Binary, "--strict-env-handling", "--config", files.Config)
	cmd.Env = append(BaseEnv(), launch.Env...)
	cmd.Dir = files.Dir
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = w, w
	prepare(cmd)

	// The death signal of Linux follows the thread that started the process.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := cmd.Start(); err != nil {
		_ = r.Close()
		_ = w.Close()
		return err
	}
	release, err := attach(cmd)
	if err != nil {
		kill(cmd)
		_ = cmd.Wait()
		_ = r.Close()
		_ = w.Close()
		return err
	}
	defer release()
	_ = w.Close()

	logged := make(chan struct{})
	go func() {
		defer close(logged)
		readLines(r, func(line string) { s.Log(redact.Replace(line)) })
	}()

	ended := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-ended:
		case <-ctx.Done():
			if !errors.Is(context.Cause(ctx), ErrForce) {
				terminate(cmd)
				select {
				case <-ended:
					return
				case <-time.After(stopGrace):
					s.Log("telegraf did not stop in time, killing it")
				}
			}
			kill(cmd)
		}
	}()
	s.state(true, restarts, nil)
	err = cmd.Wait()
	close(ended)
	<-stopped
	// a process that left a descendant behind keeps the pipe open
	_ = r.SetReadDeadline(time.Now().Add(time.Second))
	<-logged
	_ = r.Close()
	if err == nil {
		err = errors.New("exit status 0")
	}
	return err
}

// readLines gives the lines of the output, cut at maxLine.
func readLines(r io.Reader, f func(string)) {
	b := bufio.NewReaderSize(r, maxLine)
	cut := false
	for {
		line, more, err := b.ReadLine()
		if len(line) > 0 && !cut {
			f(string(line))
		}
		cut = more
		if err != nil {
			return
		}
	}
}
