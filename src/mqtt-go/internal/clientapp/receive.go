/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The messages received: the values they carry go to the tags of their
// addresses.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"mqtt-go/internal/drv"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type message struct {
	topic   string
	payload []byte
	session uint64 // that it came in
}

// inboxSize is how many messages may wait. Past it the broker has to wait.
const inboxSize = 10000

// receive handles the messages, in order, until ctx ends.
func (c *Connection) receive(ctx context.Context) {
	c.pubsub = newPubSubIn()
	var session uint64
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-c.inbox:
			if m.session != session {
				// The metadata and chunks of a session are not known to be
				// those of the next: the broker may be another one, and
				// sends what it retains again.
				session, c.pubsub = m.session, newPubSubIn()
			}
			c.handle(m.topic, m.payload)
		}
	}
}

// handle takes what a message carries. A topic of topicsAsFiles is only stored,
// one of topicsScripted only given to the scripts, and one of topicsPubSub only
// read as OPC UA PubSub.
func (c *Connection) handle(topic string, payload []byte) {
	// received because of a wildcard: Sparkplug B, and what this connection
	// publishes itself
	if strings.HasPrefix(topic, sparkplugNamespace) || c.feed.owns(topic) || c.feed.sets.own(topic, payload) {
		return
	}
	c.stat(func(s *Stats) { s.Messages++ })
	if c.log.DebugEnabled() {
		c.log.Debug(fmt.Sprintf("received %s, %d bytes", topic, len(payload)))
	}
	for _, f := range c.Cfg.Files {
		if topicMatches(topic, f) {
			if c.Files != nil {
				c.putFile(topic, payload, true)
			}
			return
		}
	}
	now, scripted := time.Now(), false
	for _, t := range c.Cfg.Scripted {
		if !topicMatches(topic, t.Topic) {
			continue
		}
		scripted = true
		if t.script == nil {
			continue
		}
		list, err := c.scripts.run(t.script, payload)
		if err != nil {
			c.messageError(t.Topic, fmt.Errorf("script of %s, topic %s: %w", t.Topic, topic, err))
			continue
		}
		for _, e := range list {
			if id, v, ok := scriptValue(e, now); ok {
				c.put(topic+"/"+id, v)
			}
		}
	}
	if scripted {
		return
	}
	for _, f := range c.Cfg.PubSubTopics {
		if topicMatches(topic, f) {
			c.handlePubSub(topic, payload, now)
			return
		}
	}
	var parsed any
	done := false
	for _, f := range c.Cfg.Topics {
		if !topicMatches(topic, f.Topic) {
			continue
		}
		if !done {
			parsed, done = parsePayload(payload), true
		}
		if f.Path == "" {
			if msg := uaData(parsed); msg != nil {
				uaValues(msg, topic, now, c.put)
				continue
			}
		}
		found := f.find(parsed)
		if len(found) == 0 && c.log.DebugEnabled() {
			c.log.Debug("nothing in the payload of " + topic + " for " + f.Path)
		}
		for _, m := range found {
			v := Value{Asdu: jsonType(m.value), Time: now}
			v.setJSON(m.value)
			c.put(topic+m.address, v)
		}
	}
}

// messageError counts an error, and logs it once per period for key.
func (c *Connection) messageError(key string, err error) {
	c.countError(err)
	if ok, n := c.errs.Allow(key, time.Now()); ok {
		jslog.Log(jslog.LevelBasic, "%s: %v (%d times)", c.Cfg.Name, err, max(n, 1))
	}
}

// put gives a value to the tags of its address, which are created if they do
// not exist.
func (c *Connection) put(addr string, v Value) {
	if len(v.Str)+len(v.JSON) > maxValue {
		c.messageError("long|"+addr, fmt.Errorf("the value of %s is too long to be stored", addr))
		return
	}
	c.stat(func(s *Stats) { s.Values++ })
	c.mu.Lock()
	defer c.mu.Unlock()
	list := c.bindings[addr]
	if len(list) == 0 {
		c.wantTag(addr, v)
		return
	}
	for _, b := range list {
		c.pub.put(b, v)
	}
}

// --- tags -------------------------------------------------------------------

func newBinding(doc bson.M) *binding {
	return &binding{ID: doc["_id"], Tag: fieldStr(doc, "tag"), Addr: fieldStr(doc, "protocolSourceObjectAddress"),
		key: drv.AnyString(doc["_id"])}
}

// bind adds a tag (mu held).
func (c *Connection) bind(b *binding) { c.bindings[b.Addr] = append(c.bindings[b.Addr], b) }

// SetBindings replaces the tags from realtimeData documents. What waits to be
// written for a tag that has another address now, or is gone, is dropped.
func (c *Connection) SetBindings(docs []bson.M) {
	keep := map[string]bool{}
	c.mu.Lock()
	was := c.tags()
	// by address too: a tag that moved may be bound to both (createSome)
	type place struct{ key, addr string }
	old := make(map[place]*binding, was)
	for _, l := range c.bindings {
		for _, b := range l {
			old[place{b.key, b.Addr}] = b
		}
	}
	c.bindings = make(map[string][]*binding, len(docs))
	for _, doc := range docs {
		b := newBinding(doc)
		if b.Addr == "" || keep[b.key] {
			continue
		}
		keep[b.key] = true
		if o := old[place{b.key, b.Addr}]; o != nil {
			b = o // the queued values are of this one
			delete(old, place{b.key, b.Addr})
		}
		c.bind(b)
	}
	for _, b := range old {
		b.gone.Store(true)
	}
	c.pub.forget()
	// before a newer value may go to these tags
	for addr := range c.pending {
		if len(c.bindings[addr]) > 0 {
			c.settle(addr)
		}
	}
	c.order = slices.DeleteFunc(c.order, func(a string) bool { _, waits := c.pending[a]; return !waits })
	c.mu.Unlock()
	if len(keep) != was {
		jslog.Log(jslog.LevelBasic, "%s: %d tags", c.Cfg.Name, len(keep))
	}
}

// tags counts the tags (mu held).
func (c *Connection) tags() (n int) {
	for _, l := range c.bindings {
		n += len(l)
	}
	return n
}

// Reload reads the tags again.
func (c *Connection) Reload(ctx context.Context) error {
	if c.LoadBindings == nil {
		return nil
	}
	c.loadMu.Lock()
	defer c.loadMu.Unlock()
	docs, err := c.LoadBindings(ctx)
	if err != nil {
		return err
	}
	c.SetBindings(docs)
	return nil
}
