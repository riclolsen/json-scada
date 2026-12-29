package jsfiles

// Some protocols name a file by numbers only (IEC 60870-5-101/104), so the
// parts of a COMTRADE record cannot be told by their extensions. They are
// recognized here by their content.

import (
	"bytes"
	"cmp"
	"context"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

const (
	maxConfigSize = 1 << 20
	// the two parts of a record are written within this time of each other
	pairWindow = time.Minute
)

// layout is what a configuration tells about its data file.
type layout struct {
	analog, digital int
	samples         int64
	format          string // ASCII, BINARY, BINARY32 or FLOAT32
}

// parseConfig reads a COMTRADE configuration (IEEE C37.111). It is strict, so
// that no other text is taken for one.
func parseConfig(data []byte) (l layout, ok bool) {
	lines := strings.Split(strings.ReplaceAll(strings.TrimRight(string(data), "\r\n \x1a"), "\r", ""), "\n")
	next := func() []string {
		if len(lines) == 0 {
			return nil
		}
		f := strings.Split(lines[0], ",")
		lines = lines[1:]
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		return f
	}
	number := func(s string) (int, bool) {
		n, err := strconv.Atoi(s)
		return n, err == nil && n >= 0 && n <= 1_000_000_000
	}

	if f := next(); len(f) < 2 || len(f) > 3 { // station, recorder, revision
		return l, false
	}
	f := next() // total, ##A, ##D
	if len(f) != 3 || !strings.HasSuffix(strings.ToUpper(f[1]), "A") || !strings.HasSuffix(strings.ToUpper(f[2]), "D") {
		return l, false
	}
	total, ok1 := number(f[0])
	a, ok2 := number(f[1][:len(f[1])-1])
	d, ok3 := number(f[2][:len(f[2])-1])
	if !ok1 || !ok2 || !ok3 || total != a+d || total == 0 || total >= len(lines) {
		return l, false
	}
	l.analog, l.digital = a, d
	lines = lines[total:]
	next() // line frequency
	f = next()
	if len(f) != 1 {
		return l, false
	}
	rates, ok1 := number(f[0])
	if !ok1 {
		return l, false
	}
	for range max(rates, 1) {
		f = next() // sample rate, last sample number
		if len(f) != 2 {
			return l, false
		}
		n, ok := number(f[1])
		if !ok {
			return l, false
		}
		l.samples = int64(n)
	}
	next() // time of the first sample
	next() // time of the trigger
	f = next()
	if len(f) != 1 || l.samples == 0 {
		return l, false
	}
	l.format = strings.ToUpper(f[0])
	return l, slices.Contains([]string{"ASCII", "BINARY", "BINARY32", "FLOAT32"}, l.format)
}

// dataSize is the size of a binary data file, 0 for ASCII, which has none.
func (l layout) dataSize() int64 {
	width := 4
	switch l.format {
	case "ASCII":
		return 0
	case "BINARY":
		width = 2
	}
	return l.samples * int64(8+l.analog*width+2*((l.digital+15)/16))
}

// holds tells whether an ASCII data file is of this configuration.
func (l layout) holds(data []byte) bool {
	data = bytes.TrimRight(data, "\r\n \x1a")
	if int64(bytes.Count(data, []byte("\n")))+1 != l.samples {
		return false
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	fields := bytes.Split(first, []byte(","))
	return len(fields) == 2+l.analog+l.digital && string(bytes.TrimSpace(fields[0])) == "1"
}

func (m *Manager) content(ctx context.Context, rec bson.M) ([]byte, error) {
	var buf bytes.Buffer
	_, err := m.bucket().DownloadToStream(ctx, rec["fileId"], &buf)
	return buf.Bytes(), err
}

// pairRecords finds, among the retrieved files of a connection that have no
// extension, the configurations and their data files. They get the extension
// in their name and one record key, which is what a viewer needs. A data file
// is paired only when a single one can be meant.
func (m *Manager) pairRecords(ctx context.Context, conn int) error {
	cur, err := m.records().Find(ctx, bson.M{
		"protocolConnectionNumber": conn,
		"direction":                "retrieved",
		"status":                   "stored",
		"content.part":             bson.M{"$in": bson.A{"", "cfg", "dat"}},
		"sourcePath":               bson.M{"$not": bson.Regex{Pattern: `\.[^/]*$`}},
	}, options.Find().SetSort(bson.D{{Key: "sourceTime", Value: 1}, {Key: "sourcePath", Value: 1}}))
	if err != nil {
		return err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return err
	}
	part := func(d bson.M) string { return jsmongo.GetString(jsmongo.GetDoc(d, "content"), "part", "") }
	set := func(d bson.M, ext, key string) error {
		name := path.Base(jsmongo.GetString(d, "sourcePath", "")) + "." + ext
		d["content"] = bson.M{"type": "comtrade", "part": ext}
		d["recordKey"] = key
		_, err := m.records().UpdateOne(ctx, bson.M{"_id": d["_id"]}, bson.M{"$set": bson.M{
			"name": name, "recordKey": key, "content.type": "comtrade", "content.part": ext}})
		return err
	}
	size := func(d bson.M) int64 { return int64(jsmongo.GetDouble(d, "size", 0)) }

	for _, d := range docs {
		if part(d) != "" || jsmongo.GetBool(jsmongo.GetDoc(d, "content"), "sniffed", false) || size(d) > maxConfigSize {
			continue
		}
		data, err := m.content(ctx, d)
		if err != nil {
			return err
		}
		if _, ok := parseConfig(data); ok {
			err = set(d, "cfg", jsmongo.GetString(d, "recordKey", ""))
		} else if bytes.HasPrefix(data, []byte("--- file type: CFG")) {
			err = set(d, "cff", jsmongo.GetString(d, "recordKey", ""))
		} else {
			_, err = m.records().UpdateOne(ctx, bson.M{"_id": d["_id"]},
				bson.M{"$set": bson.M{"content.sniffed": true}})
		}
		if err != nil {
			return err
		}
	}

	// A data file of another object address could be that of another record not
	// read yet, so the two share the folder and the address of "<ioa>-<nof>".
	address := func(d bson.M) string {
		p := jsmongo.GetString(d, "sourcePath", "")
		if i := strings.LastIndex(p, "-"); i > strings.LastIndex(p, "/") {
			return p[:i]
		}
		return p
	}
	paired := map[string]bool{}
	for _, d := range docs {
		if part(d) == "dat" {
			paired[jsmongo.GetString(d, "recordKey", "")] = true
		}
	}
	for _, c := range docs {
		key := jsmongo.GetString(c, "recordKey", "")
		if part(c) != "cfg" || paired[key] {
			continue
		}
		data, err := m.content(ctx, c)
		if err != nil {
			return err
		}
		l, ok := parseConfig(data)
		if !ok {
			continue
		}
		at := jsmongo.GetTime(c, "sourceTime")
		// how far apart the two were written, false when too far
		apart := func(d bson.M) (time.Duration, bool) {
			other := jsmongo.GetTime(d, "sourceTime")
			if at.Year() > 1970 && other.Year() > 1970 {
				dt := at.Sub(other).Abs()
				return dt, dt <= pairWindow
			}
			dt := jsmongo.GetTime(c, "createdAt").Sub(jsmongo.GetTime(d, "createdAt")).Abs()
			return dt, dt <= recordWindow
		}
		type match struct {
			doc bson.M
			dt  time.Duration
		}
		var matches []match
		for _, d := range docs {
			if part(d) != "" || address(d) != address(c) {
				continue
			}
			dt, near := apart(d)
			if !near || (l.format != "ASCII" && size(d) != l.dataSize()) {
				continue
			}
			if l.format == "ASCII" {
				data, err := m.content(ctx, d)
				if err != nil {
					return err
				}
				if !l.holds(data) {
					continue
				}
			}
			matches = append(matches, match{d, dt})
		}
		slices.SortFunc(matches, func(a, b match) int { return cmp.Compare(a.dt, b.dt) })
		if len(matches) == 0 || (len(matches) > 1 && matches[0].dt == matches[1].dt) {
			continue
		}
		if err := set(matches[0].doc, "dat", key); err != nil {
			return err
		}
		paired[key] = true
	}
	return nil
}
