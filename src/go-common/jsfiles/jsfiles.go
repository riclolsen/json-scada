// Package jsfiles is the file transfer side shared by the {json:scada} client
// drivers: it executes the requests queued in fileRequests, stores what is
// retrieved in the GridFS bucket transferFiles with its catalog entry in
// fileRecords, and scans the devices whose connection asks for automatic
// retrieval.
//
// A driver implements Remote over its protocol library and gives each file
// enabled connection to a Manager. The documents are a contract with
// server_realtime_auth (app/services/file-store.js) and docs/schema.md.
package jsfiles

import (
	"context"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// Names of the collections and of the GridFS bucket.
const (
	RecordsCollection  = "fileRecords"
	RequestsCollection = "fileRequests"
	BucketName         = "transferFiles"
)

// ErrNotSupported is returned by a Remote for an operation its protocol or
// device does not offer.
var ErrNotSupported = errors.New("operation not supported by this device or protocol")

// ErrNotConnected is returned when there is no session with the device.
var ErrNotConnected = errors.New("not connected to the device")

// Entry is one file or folder of a device.
type Entry struct {
	Name  string    `bson:"name"`
	Path  string    `bson:"path"`
	Size  int64     `bson:"size"` // negative when unknown
	Time  time.Time `bson:"time,omitempty"`
	IsDir bool      `bson:"isDir"`
}

// Caps says what can be done with the files of a device.
type Caps struct {
	List   bool `bson:"list"`
	Read   bool `bson:"read"`
	Delete bool `bson:"delete"`
	Write  bool `bson:"write"`
	Resume bool `bson:"resume"`
}

// Remote is the file service of one device. Paths use "/" separators; List
// returns entries whose Path can be given back to the other methods.
type Remote interface {
	Capabilities() Caps
	List(ctx context.Context, dir string) ([]Entry, error)
	Read(ctx context.Context, name string, offset int64, dst io.Writer) error
	Write(ctx context.Context, name string, src io.Reader, size int64) error
	Delete(ctx context.Context, name string) error
}

// Acknowledger is a Remote whose device may discard a file once it is told that
// the file arrived. ReadStored passes the whole content to store, which may
// take a few seconds, and confirms the file to the device only when store
// returns nil. It is used instead of Read.
type Acknowledger interface {
	ReadStored(ctx context.Context, name string, progress func(done int64), store func(data []byte) error) error
}

// Settings is the fileTransfer object of a protocol connection.
type Settings struct {
	Enabled                bool
	Group1                 string
	Directories            []string
	Patterns               []string
	AutoRetrieve           bool
	ScanInterval           time.Duration
	DeleteSourceAfterStore bool
	AllowDelete            bool
	AllowSend              bool
	Recursive              bool
	MaxFileSize            int64
	AllowedHours           string // "HH:MM-HH:MM", empty for any time
}

const (
	defaultMaxFileSizeMB = 64
	defaultScanSeconds   = 300
	minScanSeconds       = 10
)

// ParseSettings reads the fileTransfer object of a connection document. A
// connection without one has file transfer off.
func ParseSettings(conn bson.M) Settings {
	doc := jsmongo.GetDoc(conn, "fileTransfer")
	s := Settings{
		Enabled:                jsmongo.GetBool(doc, "enabled", false),
		Group1:                 strings.TrimSpace(jsmongo.GetString(doc, "group1", "")),
		Directories:            jsmongo.GetStringArray(doc, "directories"),
		Patterns:               jsmongo.GetStringArray(doc, "patterns"),
		AutoRetrieve:           jsmongo.GetBool(doc, "autoRetrieve", false),
		DeleteSourceAfterStore: jsmongo.GetBool(doc, "deleteSourceAfterStore", false),
		AllowDelete:            jsmongo.GetBool(doc, "allowDelete", false),
		AllowSend:              jsmongo.GetBool(doc, "allowSend", false),
		Recursive:              jsmongo.GetBool(doc, "recursive", false),
		AllowedHours:           strings.TrimSpace(jsmongo.GetString(doc, "allowedHours", "")),
	}
	scan := jsmongo.GetDouble(doc, "scanInterval", defaultScanSeconds)
	s.ScanInterval = time.Duration(max(scan, minScanSeconds) * float64(time.Second))
	mb := jsmongo.GetDouble(doc, "maxFileSizeMB", defaultMaxFileSizeMB)
	if mb <= 0 {
		mb = defaultMaxFileSizeMB
	}
	s.MaxFileSize = int64(mb * 1024 * 1024)
	return s
}

// cleanPath gives a device path "/" separators and refuses "..".
func cleanPath(p string) (string, error) {
	p = strings.ReplaceAll(p, "\\", "/")
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if len(p) > 1024 || strings.ContainsRune(p, 0) {
		return "", errors.New("invalid path")
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == ".." {
			return "", errors.New("invalid path")
		}
	}
	return p, nil
}

// InDirectories tells whether p is one of the configured folders or below one.
// Without configured folders every path is allowed.
func (s Settings) InDirectories(p string) bool {
	if len(s.Directories) == 0 {
		return true
	}
	p = strings.Trim(p, "/")
	for _, d := range s.Directories {
		d = strings.Trim(strings.ReplaceAll(d, "\\", "/"), "/")
		if d == "" || p == d || strings.HasPrefix(p, d+"/") {
			return true
		}
	}
	return false
}

// allowedPath checks a path of a request.
func (s Settings) allowedPath(p string) (string, error) {
	p, err := cleanPath(p)
	if err != nil {
		return "", err
	}
	if !s.InDirectories(p) {
		return "", errors.New("the path is outside the folders of the connection: " + p)
	}
	return p, nil
}

// Matches tells whether a file name matches the patterns (any, when none).
func (s Settings) Matches(name string) bool {
	if len(s.Patterns) == 0 {
		return true
	}
	name = strings.ToLower(name)
	for _, p := range s.Patterns {
		if ok, _ := path.Match(strings.ToLower(strings.TrimSpace(p)), name); ok {
			return true
		}
	}
	return false
}

// InHours tells whether automatic retrieval may run at time t.
func (s Settings) InHours(t time.Time) bool {
	from, to, ok := strings.Cut(s.AllowedHours, "-")
	if !ok {
		return true
	}
	minutes := func(v string) (int, bool) {
		h, m, found := strings.Cut(strings.TrimSpace(v), ":")
		hv, err := strconv.Atoi(h)
		mv := 0
		if found && err == nil {
			mv, err = strconv.Atoi(m)
		}
		return hv*60 + mv, err == nil && hv >= 0 && hv <= 24 && mv >= 0 && mv < 60
	}
	a, okA := minutes(from)
	b, okB := minutes(to)
	if !okA || !okB || a == b {
		return true
	}
	now := t.Hour()*60 + t.Minute()
	if a < b {
		return now >= a && now < b
	}
	return now >= a || now < b // over midnight
}

// recordExtensions are the parts of a COMTRADE record.
var recordExtensions = map[string]int{".cfg": 0, ".cff": 0, ".hdr": 1, ".inf": 2, ".dat": 3}

// splitRecord splits a path into the record stem and the part extension; ok
// is false when the file is not part of a COMTRADE record.
func splitRecord(p string) (stem, ext string, ok bool) {
	ext = path.Ext(p)
	lower := strings.ToLower(ext)
	if _, ok = recordExtensions[lower]; !ok {
		return p, lower, false
	}
	return p[:len(p)-len(ext)], lower, true
}
