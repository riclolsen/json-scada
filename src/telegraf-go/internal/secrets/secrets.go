/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package secrets reads the values the host administrator keeps outside the
// database. A connection only names a secret, so whoever edits the database
// can neither read a value nor send it somewhere else.
package secrets

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

const maxFile = 1 << 20

// File is the content of the secrets file: a JSON object of names and texts.
type File struct {
	values map[string]string
	// Sum changes when the file does.
	Sum [sha256.Size]byte
}

// Load reads the file of an absolute path. On Unix it must not be accessible
// to the group or to others.
func Load(path string) (File, error) {
	var f File
	if path == "" {
		return f, errors.New("this host has no secrets file")
	}
	if !filepath.IsAbs(path) {
		return f, fmt.Errorf("the path of the secrets file must be absolute: %q", path)
	}
	r, err := os.Open(path)
	if err != nil {
		return f, fmt.Errorf("secrets file: %w", err)
	}
	defer func() { _ = r.Close() }()
	st, err := r.Stat()
	if err != nil {
		return f, fmt.Errorf("secrets file: %w", err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		return f, fmt.Errorf("secrets file %s must be accessible to its owner only (chmod 600)", path)
	}
	text, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err != nil {
		return f, fmt.Errorf("secrets file: %w", err)
	}
	if len(text) > maxFile {
		return f, errors.New("secrets file is too large")
	}
	// a decoding error could quote the content
	if json.Unmarshal(text, &f.values) != nil {
		return f, errors.New("secrets file is not a JSON object of texts")
	}
	f.Sum = sha256.Sum256(text)
	return f, nil
}

// Get gives the value of a name.
func (f File) Get(name string) (string, error) {
	v := f.values[name]
	if v == "" {
		return "", fmt.Errorf("this host has no secret %q", name)
	}
	return v, nil
}

// MongoDBURI checks a connection string and returns the texts that must not
// appear in logs. manager is the connection string of JSON-SCADA itself: its
// user is refused, the input needs a monitoring user of its own. No error
// quotes the value.
func MongoDBURI(value, manager string) (redact []string, err error) {
	// telegraf expands the environment inside a text of the configuration
	if strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`"'\$`, r)
	}) {
		return nil, errors.New("the connection string has a space, quote, backslash or $: percent-encode it")
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "mongodb" && u.Scheme != "mongodb+srv") || u.Host == "" {
		return nil, errors.New("not a connection string of one MongoDB server")
	}
	redact = []string{value}
	if u.User == nil {
		return redact, nil
	}
	if name := u.User.Username(); name != "" && name == user(manager) {
		return nil, errors.New("the connection string has the user of JSON-SCADA: create a monitoring user")
	}
	if password, ok := u.User.Password(); ok && password != "" {
		_, encoded, _ := strings.Cut(u.User.String(), ":")
		raw, _, _ := strings.Cut(value[strings.Index(value, "//")+2:], "@")
		_, raw, _ = strings.Cut(raw, ":")
		redact = append(redact, password, encoded, raw)
	}
	return redact, nil
}

// user is the user name of a connection string, which may list several hosts.
func user(uri string) string {
	_, rest, ok := strings.Cut(uri, "://")
	if !ok {
		return ""
	}
	if i := strings.IndexAny(rest, "/?"); i >= 0 {
		rest = rest[:i]
	}
	i := strings.LastIndexByte(rest, '@')
	if i < 0 {
		return ""
	}
	name, _, _ := strings.Cut(rest[:i], ":")
	if decoded, err := url.PathUnescape(name); err == nil {
		return decoded
	}
	return name
}
