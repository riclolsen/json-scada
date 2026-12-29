/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"telegraf-go/internal/child"
	"telegraf-go/internal/plugins"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// PluginJobsCollection holds the questions of the server about the plugins of
// the telegraf of this node, which the server cannot run. The driver answers
// into the same document.
const PluginJobsCollection = "telegrafPluginJobs"

const pluginJobsPeriod = 500 * time.Millisecond

// descriptions keeps the answers of one telegraf executable.
type descriptions struct {
	mu   sync.Mutex
	file string // path, size and time
	list map[string]pluginList
	one  map[string]plugins.Description
}

type pluginList struct {
	Version string   `bson:"version"`
	Plugins []string `bson:"plugins"`
	// Refused is how many plugins may not be used.
	Refused int `bson:"refused"`
}

// current forgets what an executable said that was replaced (mu held).
func (d *descriptions) current(bin string) {
	id := bin
	if st, err := os.Stat(bin); err == nil {
		id = fmt.Sprint(bin, st.Size(), st.ModTime())
	}
	if d.file != id {
		d.file, d.list, d.one = id, map[string]pluginList{}, map[string]plugins.Description{}
	}
}

// listPlugins gives the plugins of a kind that may be used.
func (m *Manager) listPlugins(ctx context.Context, kind string) (pluginList, error) {
	if kind != plugins.Inputs && kind != plugins.Outputs {
		return pluginList{}, errors.New("unknown kind of plugin")
	}
	if err := m.locate(); err != nil {
		return pluginList{}, err
	}
	d := &m.described
	d.mu.Lock()
	defer d.mu.Unlock()
	d.current(m.binary)
	if l, ok := d.list[kind]; ok {
		return l, nil
	}
	version, err := child.Version(ctx, m.binary)
	if err != nil {
		return pluginList{}, err
	}
	out, err := child.Run(ctx, m.binary, "plugins", kind)
	if err != nil {
		return pluginList{}, err
	}
	l := pluginList{Version: version}
	l.Plugins, l.Refused = plugins.ParseList(kind, out)
	if len(l.Plugins) == 0 {
		return l, errors.New("telegraf lists no plugin")
	}
	d.list[kind] = l
	return l, nil
}

// describe asks telegraf for the settings of a plugin.
func (m *Manager) describe(ctx context.Context, kind, name string) (plugins.Description, error) {
	if err := plugins.CheckPlugin(kind, name); err != nil {
		return plugins.Description{}, err
	}
	if err := m.locate(); err != nil {
		return plugins.Description{}, err
	}
	d := &m.described
	d.mu.Lock()
	defer d.mu.Unlock()
	d.current(m.binary)
	if one, ok := d.one[kind+"."+name]; ok {
		return one, nil
	}
	out, err := child.Run(ctx, m.binary, "config", "--section-filter", kind, "--"+strings.TrimSuffix(kind, "s")+"-filter", name)
	if err != nil {
		return plugins.Description{}, err
	}
	one, err := plugins.Parse(kind, name, out)
	if err != nil {
		return one, err
	}
	d.one[kind+"."+name] = one
	return one, nil
}

// pluginJobs answers the questions while this node is the active one. They
// only run telegraf to print its documentation.
func (m *Manager) pluginJobs(ctx context.Context, db *mongo.Database) {
	coll := db.Collection(PluginJobsCollection)
	tick := time.NewTicker(pluginJobsPeriod)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if m.own.held() == 0 || !m.ready() {
			continue
		}
		var j struct {
			ID     any    `bson:"_id"`
			Kind   string `bson:"kind"`
			Plugin string `bson:"plugin"`
		}
		err := coll.FindOneAndUpdate(ctx,
			bson.M{"protocolDriverInstanceNumber": m.instance, "status": "pending", "expiresAt": bson.M{"$gt": time.Now()}},
			bson.M{"$set": bson.M{"status": "running", "claimedBy": m.cfg.NodeName}},
			options.FindOneAndUpdate().SetSort(bson.M{"createdAt": 1})).Decode(&j)
		if err != nil {
			if !errors.Is(err, mongo.ErrNoDocuments) && ctx.Err() == nil {
				jslog.Log(jslog.LevelDetailed, "Plugin jobs not read: %v", err)
			}
			continue
		}
		set := bson.M{"status": "done"}
		if j.Plugin == "" {
			set["result"], err = m.listPlugins(ctx, j.Kind)
		} else {
			set["result"], err = m.describe(ctx, j.Kind, j.Plugin)
		}
		if err != nil {
			set = bson.M{"status": "failed", "error": err.Error()}
		}
		if _, err := coll.UpdateOne(ctx, bson.M{"_id": j.ID}, bson.M{"$set": set}); err != nil && ctx.Err() == nil {
			jslog.Log(jslog.LevelNoLog, "Plugin job not answered: %v", err)
		}
	}
}
