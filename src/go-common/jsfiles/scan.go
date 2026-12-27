package jsfiles

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

const (
	maxAttempts      = 3
	retryDelay       = 5 * time.Minute
	incompleteAfter  = 10 * time.Minute
	maxBaseline      = 10000
	maxAutoPerQueued = 200
)

// sighting is a file as the last scan saw it.
type sighting struct {
	signature string // size and time
	stable    bool   // the same in two scans
	first     time.Time
}

func signature(e Entry) string {
	return fmt.Sprintf("%d|%d", e.Size, e.Time.UnixMilli())
}

// fingerprint identifies a file that was already there when automatic
// retrieval of its folder was turned on.
func fingerprint(e Entry) string {
	sum := sha256.Sum256([]byte(e.Path + "|" + signature(e)))
	return hex.EncodeToString(sum[:8])
}

// errTooMany is a folder whose files cannot all be remembered. Automatic
// retrieval leaves it alone: what it did not remember would look new.
var errTooMany = fmt.Errorf("more than %d files", maxBaseline)

// files lists the files of a folder that match the patterns.
func files(ctx context.Context, remote Remote, s Settings, dir string, depth int) ([]Entry, error) {
	entries, err := remote.List(ctx, dir)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range entries {
		if e.IsDir {
			if s.Recursive && depth < maxRecursiveDepth {
				sub, err := files(ctx, remote, s, e.Path, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, sub...)
				if len(out) > maxListEntries {
					return nil, errTooMany
				}
			}
			continue
		}
		if s.Matches(e.Name) {
			out = append(out, e)
		}
		if len(out) > maxListEntries {
			return nil, errTooMany
		}
	}
	return out, nil
}

// scan looks for new files on the device and queues their retrieval. Files
// present when the folder was first scanned are left alone: they can be chosen
// by hand. A file is taken when its size and time are the same in two scans.
func (m *Manager) scan(ctx context.Context, c *Connection) {
	c.nextScan = time.Now().Add(c.Settings.ScanInterval)
	if !c.Settings.InHours(time.Now()) {
		return
	}
	// one automatic request at a time
	f := m.queueFilter(c)
	f["createdBy"] = "schedule"
	f["status"] = bson.M{"$in": bson.A{"pending", "running"}}
	if n, err := m.requests().CountDocuments(ctx, f); err != nil || n > 0 {
		return
	}
	if err := m.queueNewFiles(ctx, c); err != nil {
		jslog.Log(jslog.LevelDetailed, "%s - Files: scan: %v", c.Name, err)
	}
}

func (m *Manager) queueNewFiles(ctx context.Context, c *Connection) error {
	remote, release, err := c.Open(ctx)
	if err != nil {
		return err
	}
	defer release()
	if caps := remote.Capabilities(); !caps.List || !caps.Read {
		return ErrNotSupported
	}

	conns := m.DB.Collection(jsmongo.ProtocolConnectionsCollectionName)
	var doc bson.M
	if err := conns.FindOne(ctx, bson.M{"protocolConnectionNumber": c.Number}).Decode(&doc); err != nil {
		return err
	}
	state := jsmongo.GetDoc(doc, "fileTransferState")
	knownDirs := jsmongo.GetStringArray(state, "baselineDirs")
	baseline := map[string]bool{}
	for _, v := range jsmongo.GetStringArray(state, "baseline") {
		baseline[v] = true
	}

	dirs := c.Settings.Directories
	if len(dirs) == 0 {
		dirs = []string{""}
	}
	var entries []Entry
	var newDirs []string
	var newBaseline []string
	for _, dir := range dirs {
		found, err := files(ctx, remote, c.Settings, dir, 0)
		if err == nil && !slices.Contains(knownDirs, dir) && len(baseline)+len(found) > maxBaseline {
			err = errTooMany
		}
		if errors.Is(err, errTooMany) {
			if !c.saidMany[dir] {
				if c.saidMany == nil {
					c.saidMany = map[string]bool{}
				}
				c.saidMany[dir] = true
				jslog.Log(jslog.LevelBasic, "%s - Files: %q: %v: not retrieved automatically", c.Name, dir, err)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("list %q: %w", dir, err)
		}
		if !slices.Contains(knownDirs, dir) {
			newDirs = append(newDirs, dir)
			for _, e := range found {
				newBaseline = append(newBaseline, fingerprint(e))
				baseline[fingerprint(e)] = true
			}
		}
		entries = append(entries, found...)
	}
	if len(newDirs) > 0 {
		_, err := conns.UpdateOne(ctx, bson.M{"protocolConnectionNumber": c.Number}, bson.M{
			"$addToSet": bson.M{
				"fileTransferState.baselineDirs": bson.M{"$each": newDirs},
				"fileTransferState.baseline":     bson.M{"$each": append([]string{}, newBaseline...)},
			},
		})
		if err != nil {
			return err
		}
	}

	seen := map[string]sighting{}
	for _, e := range entries {
		s := sighting{signature: signature(e), first: time.Now()}
		if last, ok := c.seen[e.Path]; ok && last.signature == s.signature {
			s.stable, s.first = true, last.first
		}
		seen[e.Path] = s
	}
	c.seen = seen

	paths, incomplete, err := m.newFiles(ctx, c, entries, baseline)
	if err != nil || len(paths) == 0 {
		return err
	}
	_, err = m.requests().InsertOne(ctx, bson.M{
		"type":                         "retrieve",
		"protocolDriver":               m.Driver,
		"protocolDriverInstanceNumber": m.Instance,
		"protocolConnectionNumber":     c.Number,
		"params": bson.M{"paths": paths, "incomplete": incomplete, "auto": true,
			"deleteSource": c.Settings.DeleteSourceAfterStore},
		"status":     "pending",
		"createdBy":  "schedule",
		"createdAt":  time.Now(),
		"seenAt":     time.Now(),
		"leaseUntil": nil,
		"result":     nil,
		"error":      "",
	})
	return err
}

// wanted tells whether the catalog asks for the file.
func (m *Manager) wanted(ctx context.Context, c *Connection, e Entry) (bool, error) {
	cur, err := m.records().Find(ctx, identity(c.Number, e))
	if err != nil {
		return false, err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return false, err
	}
	if len(docs) == 0 {
		return true, nil
	}
	d := docs[0]
	if jsmongo.GetString(d, "status", "") != "failed" {
		return false, nil // stored, in quarantine or deleted by a person
	}
	return jsmongo.GetInt(d, "attempts", 0) < maxAttempts &&
		time.Since(jsmongo.GetTime(d, "failedAt")) > retryDelay*time.Duration(jsmongo.GetInt(d, "attempts", 0)), nil
}

// newFiles picks the stable files the catalog lacks, a COMTRADE record at a
// time, and the ones taken without their data file.
func (m *Manager) newFiles(ctx context.Context, c *Connection, entries []Entry, baseline map[string]bool) (paths, incomplete []string, err error) {
	groups := map[string][]Entry{}
	var order []string
	slices.SortStableFunc(entries, recordOrder)
	for _, e := range entries {
		stem, _, isRecord := splitRecord(e.Path)
		key := e.Path
		if isRecord {
			key = stem + "|record"
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], e)
	}
	for _, key := range order {
		group := groups[key]
		var take []string
		stable, hasCfg, hasDat := true, false, false
		var first time.Time
		for _, e := range group {
			_, ext, _ := splitRecord(e.Path)
			s := c.seen[e.Path]
			stable = stable && s.stable
			if first.IsZero() || s.first.Before(first) {
				first = s.first
			}
			hasCfg = hasCfg || ext == ".cfg"
			hasDat = hasDat || ext == ".dat"
			if baseline[fingerprint(e)] {
				continue
			}
			want, err := m.wanted(ctx, c, e)
			if err != nil {
				return nil, nil, err
			}
			if want {
				take = append(take, e.Path)
			}
		}
		if !stable || len(take) == 0 {
			continue
		}
		if strings.HasSuffix(key, "|record") && hasCfg && !hasDat {
			// the recorder may still be writing the data file
			if time.Since(first) < incompleteAfter {
				continue
			}
			incomplete = append(incomplete, take...)
		}
		paths = append(paths, take...)
		if len(paths) >= maxAutoPerQueued {
			break
		}
	}
	return paths, incomplete, nil
}
