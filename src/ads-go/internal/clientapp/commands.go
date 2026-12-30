/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Commands: commandsQueue inserts for this connection become writes to the
// PLC, one at a time in arrival order. A command is claimed in MongoDB before
// anything is done with it and is sent at most once: an unanswered write may
// have been carried out. Each command opens the variable it writes, so that it
// never uses a handle or a type of a program that is no more.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"ads-go/internal/drv"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/otfabric/go-ads/ams"
	"github.com/otfabric/go-ads/client"
	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	// readBackWait is the time the PLC has to use a value before it is read.
	readBackWait = 100 * time.Millisecond
	// groupSystem is the first index group of the services of a device: its
	// inputs and outputs, handles and sum commands. Commands write below it.
	groupSystem = 0xF000
)

const (
	noConfirmation = "no confirmation from the PLC, the command may have been executed"
	noConnection   = "no connection to the PLC"
	expiredCommand = "command expired"
)

// scale is the conversion of a command tag.
type scale struct{ k1, k2 float64 }

// apply is the number to write for the value of a command.
func (k scale) apply(v float64) float64 {
	if k.k1 == 0 {
		return v
	}
	return (v - k.k2) / k.k1
}

// refusal is a command that was not sent.
type refusal string

func (r refusal) Error() string { return string(r) }

func refusef(format string, a ...any) error { return refusal(fmt.Sprintf(format, a...)) }

// Revoke ends the node's term: commands received in it are not sent, even if
// the node becomes active again before they are.
func (c *Connection) Revoke() { c.owner.Revoke() }

// HandleCommand executes one commandsQueue document.
func (c *Connection) HandleCommand(ctx context.Context, doc bson.M) {
	term := c.owner.Term()
	if !c.Cfg.CommandsEnabled {
		c.log.Info("command ignored, commands are disabled for this connection")
		return
	}
	owns := func() bool { return term.Err() == nil && (c.Active == nil || c.Active()) }
	if !owns() {
		c.log.Info("command ignored, this node is not the active one")
		return
	}
	if !c.claim(ctx, doc) {
		return
	}
	note, err := c.execute(ctx, doc, owns)
	if err == nil {
		c.stat(func(s *Stats) { s.CommandsOk++ })
		c.ack(doc, true, note)
		return
	}
	text := commandText(err)
	c.secCommandFailed(doc, err)
	var r refusal
	if errors.As(err, &r) {
		c.stat(func(s *Stats) { s.CommandsFailed++ })
	} else {
		c.stat(func(s *Stats) { s.CommandsFailed++ })
		c.countError(err, "command "+fieldStr(doc, "tag")+": "+text)
	}
	c.ack(doc, false, text)
}

// commandText is the failure of a command as the operator reads it.
func commandText(err error) string {
	var r refusal
	switch {
	case errors.As(err, &r):
		return string(r)
	case errors.Is(err, client.ErrOutcomeUnknown):
		return noConfirmation
	case returnCode(err) != 0:
		return "refused by the PLC: " + returnCode(err).Error()
	}
	return "not sent: " + err.Error()
}

// claim reports whether the command is this process's to execute. When that
// cannot be told, the command is left alone, without an acknowledgement that
// could overwrite another node's.
func (c *Connection) claim(ctx context.Context, doc bson.M) bool {
	if c.Commands == nil {
		return true
	}
	cctx, cancel := context.WithTimeout(ctx, jscommands.WriteTimeout)
	defer cancel()
	ok, err := c.Commands.Claim(cctx, doc["_id"])
	switch {
	case err != nil:
		jslog.Log(jslog.LevelBasic, "%s: command %s not executed, it could not be claimed: %v", c.Cfg.Name, fieldStr(doc, "tag"), err)
		return false
	case !ok:
		c.log.Info("command ignored, it was already taken: " + fieldStr(doc, "tag"))
	}
	return ok
}

func (c *Connection) ack(doc bson.M, ok bool, desc string) {
	res := "NAK"
	if ok {
		res = "ACK"
	}
	jslog.Log(jslog.LevelBasic, "%s: command %s -> %s (%s)", c.Cfg.Name, fieldStr(doc, "tag"), res, desc)
	if c.Commands == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), jscommands.WriteTimeout)
	defer cancel()
	if err := c.Commands.Ack(ctx, doc["_id"], ok, desc); err != nil {
		jslog.Log(jslog.LevelBasic, "%s: command ack update failed: %v", c.Cfg.Name, err)
	}
}

// command is what a commandsQueue document asks for.
type command struct {
	port uint16
	addr Address
	asdu string
	// number is the value of the command, before scale; text is that of a
	// text type.
	number float64
	text   *string
	scale  scale
}

// parseCommand reads a document: what can be told without the PLC.
func (c *Connection) parseCommand(doc bson.M) (command, error) {
	var w command
	var err error
	if w.addr, err = ParseAddress(fieldStr(doc, "protocolSourceObjectAddress")); err != nil {
		return w, refusal(err.Error())
	}
	if w.port, err = parseAmsPort(fieldStr(doc, "protocolSourceCommonAddress"), c.Cfg.AmsPort); err != nil {
		return w, refusal(err.Error())
	}
	w.asdu = fieldStr(doc, "protocolSourceASDU")
	if w.addr.Direct() {
		if w.addr.Group >= groupSystem {
			return w, refusef("address %s: inputs, outputs and system services are not written", w.addr)
		}
		if w.asdu == "" {
			return w, refusef("address %s: a direct address needs its type in protocolSourceASDU", w.addr)
		}
		if _, err := directSize(w.asdu, w.addr); err != nil {
			return w, refusal(err.Error())
		}
	}
	if s, ok := doc["valueString"].(string); ok {
		w.text = &s
	}
	w.scale = c.commandScale(doc)
	if v, ok := drv.CommandNumber(doc["value"]); ok {
		w.number = v
	} else {
		w.number = noNumber
	}
	return w, nil
}

// commandScale is the conversion of the command tag (or, unknown here, of the
// command document): the value sent is (value - kconv2) / kconv1.
func (c *Connection) commandScale(doc bson.M) scale {
	if doc["pointKey"] != nil {
		c.mu.Lock()
		k, ok := c.scales[drv.AnyString(doc["pointKey"])]
		c.mu.Unlock()
		if ok {
			return k
		}
	}
	return scale{finite(drv.Num(doc, "kconv1", 1), 1), finite(drv.Num(doc, "kconv2", 0), 0)}
}

// execute sends one command and publishes the value read back. The note is the
// resultDescription of an accepted command.
func (c *Connection) execute(ctx context.Context, doc bson.M, owns func() bool) (note string, err error) {
	ts := jsmongo.GetTime(doc, "timeTag")
	if ts.IsZero() {
		return "", refusal("command without a valid timeTag")
	}
	deadline := drv.CommandDeadline(ts, time.Now())
	expired := func() bool { return !time.Now().Before(deadline) }
	if expired() {
		return "", refusal(expiredCommand)
	}
	w, err := c.parseCommand(doc)
	if err != nil {
		return "", err
	}
	c.secCommand(doc, w.number)
	s := c.current()
	if s == nil {
		return "", refusal(noConnection)
	}
	d := s.cl.Device(ams.Addr{NetID: s.netID, Port: w.port})
	// ready is checked right before the write: the requests that prepare it
	// take time.
	ready := func() error {
		st, err := d.State(ctx)
		switch {
		case returnCode(err) == adscodec.CodeTargetPortNotFound:
			return refusef("no runtime at AMS port %d", w.port)
		case err != nil:
			return refusef("not sent, the state of the PLC cannot be read: %v", err)
		case st.ADS != adscodec.StateRun:
			return refusef("the PLC is in state %s, not Run", st.ADS)
		case !owns():
			return refusal("this node is no longer the active one")
		case expired():
			return refusal(expiredCommand)
		case c.current() != s:
			return refusal(noConnection)
		}
		return ctx.Err()
	}
	if w.addr.Direct() {
		return c.writeDirect(ctx, d, w, ready)
	}
	return c.writeSymbol(ctx, s, d, w, ready)
}

func (c *Connection) writeDirect(ctx context.Context, d *client.Device, w command, ready func() error) (string, error) {
	data, err := encodeDirect(w.asdu, w)
	if err != nil {
		return "", err
	}
	if err := ready(); err != nil {
		return "", err
	}
	if err := d.Write(ctx, w.addr.Group, w.addr.Offset, data); err != nil {
		return "", err
	}
	if !sleepCtx(ctx, readBackWait) {
		return "OK", nil
	}
	seq := c.seq.Add(1)
	raw, err := d.Read(ctx, w.addr.Group, w.addr.Offset, len(data))
	if err != nil || len(raw) != len(data) {
		return "OK - the value could not be read back", nil
	}
	current := stillRuns(ctx, d)
	for _, b := range c.boundTo(w) {
		if current && b.size <= len(raw) {
			c.pub.put(b, b.Asdu, decodeDirect(b.Asdu, raw[:b.size]), cotSpontaneous, false, seq)
		}
	}
	return readBackNote(decodeDirect(w.asdu, data), decodeDirect(w.asdu, raw)), nil
}

func (c *Connection) writeSymbol(ctx context.Context, s *session, d *client.Device, w command, ready func() error) (string, error) {
	h, err := d.Open(ctx, w.addr.Name)
	if err != nil {
		if returnCode(err) == adscodec.CodeTargetPortNotFound {
			return "", refusef("no runtime at AMS port %d", w.port)
		}
		if returnCode(err) != 0 || unsendable(err) {
			return "", refusal(itemText(err))
		}
		return "", refusef("not sent, the variable could not be opened: %v", err)
	}
	// also after the connection has ended its context
	defer func() {
		cctx, cancel := context.WithTimeout(context.Background(), c.Cfg.Timeout)
		defer cancel()
		_ = h.Close(cctx)
	}()
	sym := h.Symbol()
	types, err := c.typesFor(ctx, s, d, w.port, sym)
	if err != nil {
		return "", err
	}
	data, err := encodeSymbol(types, sym, w)
	if err != nil {
		return "", err
	}
	if err := ready(); err != nil {
		return "", err
	}
	if err := h.Write(ctx, data); err != nil {
		return "", err
	}
	if !sleepCtx(ctx, readBackWait) {
		return "OK", nil
	}
	seq := c.seq.Add(1)
	raw, err := h.Read(ctx)
	if err != nil || len(raw) != len(data) {
		return "OK - the value could not be read back", nil
	}
	v := decodeSymbol(types, sym, raw)
	current := stillRuns(ctx, d)
	for _, b := range c.boundTo(w) {
		if current && checkSymbol(types, sym, b.Asdu) == nil {
			c.pub.put(b, sym.Type, v, cotSpontaneous, false, seq)
		}
	}
	return readBackNote(decodeSymbol(types, sym, data), v), nil
}

// stillRuns reports, after a read back, that its value is current: a runtime
// stopped since the write has its tags marked, and they stay so.
func stillRuns(ctx context.Context, d *client.Device) bool {
	st, err := d.State(ctx)
	return err == nil && st.ADS == adscodec.StateRun
}

// readBackNote tells when the PLC has another value than the one written. The
// command was accepted all the same: the program may have used it already.
func readBackNote(written, read Value) string {
	if written != read {
		return "OK - the PLC has another value now: " + read.Str
	}
	return "OK"
}

// boundTo are the tags that read what a command wrote.
func (c *Connection) boundTo(w command) (out []*binding) {
	list, _ := c.currentBindings()
	for _, b := range list {
		if b.Port == w.port && b.Addr.id() == w.addr.id() {
			out = append(out, b)
		}
	}
	return out
}

// cachedTypes is the table of types read for commands.
type cachedTypes struct {
	s *session
	t *client.Types
}

// typesFor is the table of types for a symbol: the elementary ones when that
// is enough, else that of the device, read again when its program changed.
// Only the command worker calls it.
func (c *Connection) typesFor(ctx context.Context, s *session, d *client.Device, port uint16, sym adscodec.Symbol) (*adscodec.Types, error) {
	if elementary(sym.Type) {
		return adscodec.NewTypes(nil, adscodec.TypeLimits{})
	}
	have := c.cmdTypes[port]
	if have.s == s && have.t.Check(ctx) == nil {
		return have.t.Table(), nil
	}
	t, err := d.Types(ctx)
	if err != nil {
		return nil, refusef("not sent, the types of the PLC cannot be read: %v", err)
	}
	c.cmdTypes[port] = cachedTypes{s, t}
	return t.Table(), nil
}
