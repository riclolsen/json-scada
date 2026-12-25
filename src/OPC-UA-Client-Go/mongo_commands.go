/*
 * OPC-UA Client Protocol driver for {json:scada}, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Command execution. Port of MongoCommands.cs: a change stream on
// commandsQueue picks up inserts, and each command is either a Write of the
// Value attribute or, when the ASDU says "method", a Call.

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"github.com/gopcua/opcua"
	"github.com/gopcua/opcua/id"
	"github.com/gopcua/opcua/ua"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// commandExpiry is how old a queued command may be before it is refused.
const commandExpiry = jscommands.DefaultExpiry

// commandTimeout is the TimeoutHint the C# driver puts on the write.
const commandTimeout = 10 * time.Second

// commandQueueSize bounds the commands waiting for one connection.
const commandQueueSize = 256

// queuedCommand is a command and the term as active node it was taken in.
type queuedCommand struct {
	doc  bson.M
	term context.Context
}

// commandDispatcher outlives the change stream: what is queued, and how far
// the stream was read, survive a reconnection (deviation D47).
type commandDispatcher struct {
	conns   []*OPCUAConnection
	workers map[*OPCUAConnection]chan queuedCommand
	running sync.WaitGroup
	resume  bson.Raw
}

// commandsLoop watches commandsQueue for inserted commands.
func commandsLoop(ctx context.Context, cfg jsconfig.Config, conns []*OPCUAConnection) {
	d := &commandDispatcher{conns: conns, workers: map[*OPCUAConnection]chan queuedCommand{}}
	defer d.running.Wait() // let in-flight commands report

	// One client for the life of the process: the workers hold its
	// collections, and it reconnects by itself.
	var cli *mongo.Client
	for ctx.Err() == nil {
		var err error
		if cli, _, err = jsmongo.ConnectAndPing(cfg); err == nil {
			break
		}
		jslog.Log(jslog.LevelNoLog, "Exception MongoCmd")
		jslog.Log(jslog.LevelNoLog, "%v", err)
		sleepCtx(ctx, 3*time.Second)
	}
	if cli == nil {
		return
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()
	db := cli.Database(cfg.MongoDatabaseName)
	collCmds := db.Collection(jsmongo.CommandsQueueCollectionName)

	for ctx.Err() == nil {
		if err := d.watch(ctx, db, collCmds); err != nil && ctx.Err() == nil {
			jslog.Log(jslog.LevelNoLog, "Exception MongoCmd")
			jslog.Log(jslog.LevelNoLog, "%v", err)
			if resumeTokenLost(err) {
				jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - the stream cannot be resumed; commands queued meanwhile are not executed")
				d.resume = nil
			}
			sleepCtx(ctx, 3*time.Second)
		}
	}
}

// resumeTokenLost reports a stream that cannot continue from its token.
func resumeTokenLost(err error) bool {
	var se mongo.ServerError
	return errors.As(err, &se) &&
		(se.HasErrorCode(286) || se.HasErrorCode(280) || se.HasErrorLabel("NonResumableChangeStreamError"))
}

// watch reads the change stream until it fails.
func (d *commandDispatcher) watch(ctx context.Context, db *mongo.Database, collCmds *mongo.Collection) error {
	if err := jsmongo.Ping(db, 1*time.Second); err != nil {
		return err
	}

	opts := options.ChangeStream().SetFullDocument(options.UpdateLookup).SetMaxAwaitTime(time.Second)
	if d.resume != nil {
		opts.SetResumeAfter(d.resume)
	}
	cs, err := collCmds.Watch(ctx, jscommands.InsertOnlyPipeline(), opts)
	if err != nil {
		return err
	}
	defer cs.Close(context.Background())

	jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - Start listening for commands via changestream...")

	save := func() {
		if token := cs.ResumeToken(); token != nil {
			d.resume = append(bson.Raw(nil), token...)
		}
	}
	save()
	for ctx.Err() == nil {
		if !cs.TryNext(ctx) {
			if err := cs.Err(); err != nil {
				return err
			}
			if cs.ID() == 0 {
				break
			}
			save()
			continue
		}
		var ev struct {
			FullDocument bson.M `bson:"fullDocument"`
		}
		if err := cs.Decode(&ev); err != nil {
			jslog.Log(jslog.LevelDetailed, "MongoDB CMD CS - decode: %v", err)
		} else {
			d.dispatch(ctx, collCmds, ev.FullDocument)
		}
		save()
	}
	return errors.New("command change stream closed")
}

// dispatch hands a command to the worker of its connection.
//
// deviation D33: each connection runs its commands on its own worker, in
// arrival order. One slow or dead server used to hold the stream for up to
// 20 s per command while every other connection's commands aged past the
// expiry.
func (d *commandDispatcher) dispatch(ctx context.Context, collCmds *mongo.Collection, doc bson.M) {
	term := commandOwner.Term()
	// parity: commands are executed by the active node only.
	if !redundancy.Active() {
		return
	}
	conn := connByNumber(d.conns, jsmongo.GetInt(doc, "protocolSourceConnectionNumber", 0))
	if conn == nil {
		return // not a connection of this driver instance
	}
	queue, ok := d.workers[conn]
	if !ok {
		queue = make(chan queuedCommand, commandQueueSize)
		d.workers[conn] = queue
		d.running.Add(1)
		go func() {
			defer d.running.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case c := <-queue:
					// A command read after a reconnection may have been
					// dealt with already.
					if commandSettled(ctx, collCmds, c.doc["_id"]) {
						continue
					}
					handleCommand(ctx, c.term, collCmds, d.conns, c.doc)
				}
			}
		}()
	}
	select {
	case queue <- queuedCommand{doc, term}:
	default:
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - too many commands waiting, refusing one", conn.Name)
		conn.secCommandRefused(kindFloodCommands, doc,
			fmt.Sprintf("more than %d commands waiting for the server, refused", commandQueueSize), "")
		cancelCommand(ctx, collCmds, doc["_id"], "busy")
	}
}

// commandSettled reports a command already delivered or cancelled. A command
// that cannot be read back is left to the expiry check.
func commandSettled(ctx context.Context, collCmds *mongo.Collection, docID any) bool {
	tctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	n, err := collCmds.CountDocuments(tctx, bson.M{"_id": docID, "$or": bson.A{
		bson.M{"ackTimeTag": bson.M{"$exists": true}},
		bson.M{"cancelReason": bson.M{"$exists": true}},
	}})
	return err == nil && n > 0
}

// handleCommand validates one queued command and dispatches it.
func handleCommand(ctx, term context.Context, collCmds *mongo.Collection, conns []*OPCUAConnection, doc bson.M) {
	if doc == nil {
		return
	}
	connNumber := jsmongo.GetInt(doc, "protocolSourceConnectionNumber", 0)
	jslog.Log(jslog.LevelDetailed, "MongoDB CMD CS - Looking for connection %d...", connNumber)

	conn := connByNumber(conns, connNumber)
	if conn == nil {
		return // not a connection of this driver instance
	}

	docID := doc["_id"]
	address := jsmongo.GetString(doc, "protocolSourceObjectAddress", "")
	asdu := jsmongo.GetString(doc, "protocolSourceASDU", "")
	value, valueString, invalid := commandValue(asdu, doc)

	// Expired: the operator's intent is stale, so refuse rather than act.
	age := time.Since(jsmongo.GetTime(doc, "timeTag"))
	if age > commandExpiry {
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Address %s value %v Command Timeout Expired, %v Seconds old",
			conn.Name, address, value, age.Seconds())
		conn.secCommandRefused(kindCmdStaleTime, doc,
			fmt.Sprintf("command older than its expiry (%.0f s), not sent", age.Seconds()), "")
		cancelCommand(ctx, collCmds, docID, "expired")
		return
	}

	if !stillOwned(term) {
		cancelNotActive(ctx, collCmds, conn, docID)
		return
	}

	if invalid != "" {
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Address %s - %s", conn.Name, address, invalid)
		conn.secCommandRefused(kindCmdWrongType, doc, "command not sent: "+invalid, "")
		cancelCommand(ctx, collCmds, docID, invalid)
		return
	}

	cli := conn.Client()
	if cli == nil || cli.State() != opcua.Connected || !conn.CommandsEnabled {
		reason := "not connected"
		what := " Not Connected"
		if !conn.CommandsEnabled {
			reason = "commands disabled"
			what = " Commands Disabled"
			conn.secCommandRefused(kindCmdRejected, doc, "commands are disabled on the connection", "")
		}
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s Address %s value %v%s", conn.Name, address, value, what)
		cancelCommand(ctx, collCmds, docID, reason)
		return
	}

	conn.secCommand(collCmds.Database().Collection(jsmongo.RealtimeDataCollectionName), doc, asdu, value)

	// An OPC UA method is invoked through the Call service, not written as
	// a Value attribute.
	if strings.EqualFold(asdu, "method") {
		callMethod(ctx, term, collCmds, conn, cli, doc, address, valueString)
		return
	}

	writeValue(ctx, term, collCmds, conn, cli, doc, address, asdu, value, valueString)
}

// callMethod resolves the object owning a method and calls it.
func callMethod(ctx, term context.Context, collCmds *mongo.Collection, conn *OPCUAConnection, cli *opcua.Client, doc bson.M, address, valueString string) {
	docID := doc["_id"]
	ok := false
	resultDescription := ""
	expired := false
	notOwned := false

	err := func() error {
		methodID, err := ua.ParseNodeID(address)
		if err != nil {
			conn.secCommandRefused(kindCmdObjectUnknown, doc, "the command's address is not a valid node id", "")
			return err
		}

		objectID, err := methodParent(ctx, cli, methodID)
		if errors.Is(err, errNoMethodParent) {
			conn.secCommandRefused(kindCmdObjectUnknown, doc, "the method has no parent object on the server", "")
			return err
		}
		if err != nil {
			conn.secCommandFailed(doc, "Browse", err)
			return err
		}

		args, err := typedMethodArguments(valueString, methodInputTypes(ctx, cli, methodID))
		if err != nil {
			conn.secCommandRefused(kindCmdWrongType, doc, "the method's arguments: "+err.Error(), "")
			return err
		}

		// The lookups above take requests to the server: the command may
		// have expired meanwhile.
		if commandExpired(conn, doc) {
			expired = true
			return nil
		}
		if !stillOwned(term) {
			notOwned = true
			return nil
		}

		callCtx, cancel := context.WithTimeout(ctx, commandTimeout)
		defer cancel()
		res, err := cli.Call(callCtx, &ua.CallMethodRequest{
			ObjectID:       objectID,
			MethodID:       methodID,
			InputArguments: args,
		})
		outcome := ""
		switch {
		case err != nil:
			outcome = err.Error()
		default:
			outcome = statusCodeName(res.StatusCode)
		}
		// Reported after the dispatch: telling what the method is takes
		// requests to the server, which must not delay the command.
		go conn.secMethodCall(cli, doc, methodID, objectID, len(args), outcome)
		if err != nil {
			conn.secCommandFailed(doc, "Call", err)
			return err
		}
		if !statusIsGood(res.StatusCode) {
			conn.secCommandAnswer(doc, "Call", res.StatusCode)
			return errors.New(statusCodeName(res.StatusCode))
		}

		ok = true
		if len(res.OutputArguments) == 0 {
			resultDescription = "OK"
		} else {
			outs := make([]string, 0, len(res.OutputArguments))
			for _, o := range res.OutputArguments {
				outs = append(outs, fmt.Sprint(o.Value()))
			}
			resultDescription = "OK: " + strings.Join(outs, ",")
		}
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Method called: %s - %s", conn.Name, address, resultDescription)
		return nil
	}()

	if notOwned {
		cancelNotActive(ctx, collCmds, conn, docID)
		return
	}
	if expired {
		cancelCommand(ctx, collCmds, docID, "expired")
		return
	}
	if err != nil {
		ok = false
		resultDescription = err.Error()
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Method call error: %v", conn.Name, err)
	}

	ackCommand(ctx, collCmds, docID, ok, resultDescription)
}

// methodParent finds the object a method belongs to, which the Call service
// requires alongside the method itself.
// errNoMethodParent: the server answered, and the method has no parent
// object.
var errNoMethodParent = errors.New("could not resolve parent object for method")

func methodParent(ctx context.Context, cli *opcua.Client, methodID *ua.NodeID) (*ua.NodeID, error) {
	browseCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	resp, err := cli.Browse(browseCtx, &ua.BrowseRequest{
		View:                          &ua.ViewDescription{ViewID: ua.NewTwoByteNodeID(0)},
		RequestedMaxReferencesPerNode: 0,
		NodesToBrowse: []*ua.BrowseDescription{{
			NodeID:          methodID,
			BrowseDirection: ua.BrowseDirectionInverse,
			ReferenceTypeID: ua.NewNumericNodeID(0, id.HierarchicalReferences),
			IncludeSubtypes: true,
			NodeClassMask:   uint32(ua.NodeClassObject),
			ResultMask:      uint32(ua.BrowseResultMaskAll),
		}},
	})
	if err != nil {
		return nil, err
	}
	if len(resp.Results) == 0 || len(resp.Results[0].References) == 0 {
		return nil, errNoMethodParent
	}
	return ua.NewNodeIDFromExpandedNodeID(resp.Results[0].References[0].NodeID), nil
}

// methodInputTypes reads the data types of a method's input arguments from
// its InputArguments property (best effort: nil when the server does not say).
func methodInputTypes(ctx context.Context, cli *opcua.Client, methodID *ua.NodeID) []uint32 {
	readCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	resp, err := cli.Browse(readCtx, &ua.BrowseRequest{
		View: &ua.ViewDescription{ViewID: ua.NewTwoByteNodeID(0)},
		NodesToBrowse: []*ua.BrowseDescription{{
			NodeID:          methodID,
			BrowseDirection: ua.BrowseDirectionForward,
			ReferenceTypeID: ua.NewNumericNodeID(0, id.HasProperty),
			IncludeSubtypes: true,
			NodeClassMask:   uint32(ua.NodeClassVariable),
			ResultMask:      uint32(ua.BrowseResultMaskAll),
		}},
	})
	if err != nil || len(resp.Results) == 0 {
		return nil
	}
	for _, ref := range resp.Results[0].References {
		if ref.BrowseName == nil || ref.BrowseName.Name != "InputArguments" {
			continue
		}
		v, err := cli.Node(ua.NewNodeIDFromExpandedNodeID(ref.NodeID)).Value(readCtx)
		if err != nil || v == nil {
			return nil
		}
		list, ok := v.Value().([]*ua.ExtensionObject)
		if !ok {
			return nil
		}
		types := make([]uint32, len(list))
		for i, eo := range list {
			if eo == nil {
				continue
			}
			if a, ok := eo.Value.(*ua.Argument); ok && a != nil && a.DataType != nil &&
				a.DataType.Namespace() == 0 && a.ValueRank < 0 {
				types[i] = a.DataType.IntID()
			}
		}
		return types
	}
	return nil
}

// methodArguments is typedMethodArguments without knowing the types.
func methodArguments(valueString string) ([]*ua.Variant, error) {
	return typedMethodArguments(valueString, nil)
}

// typedMethodArguments builds the optional input arguments, given as a JSON
// array in valueString. types holds the declared data type of each argument,
// nil when the server does not say what the method takes.
//
// A valueString that does not look like a list is no arguments (parity: the
// HMI sends "1" or a state text with a method call). One that does must be a
// well formed array, and its length must match the declared arguments
// (deviation D48).
//
// deviation D34: when the server declares the argument types, each element
// is converted to its declared type (a whole number for an Int32 parameter
// must not travel as an Int64, which servers refuse). Without a declared
// type, or for types not handled here, typing is best effort, the ladder the
// C# driver used: bool, then integer, then float, then string.
func typedMethodArguments(valueString string, types []uint32) ([]*ua.Variant, error) {
	var raw []any
	if s := strings.TrimSpace(valueString); strings.HasPrefix(s, "[") {
		var ok bool
		if raw, ok = decodeJSONArray(s); !ok {
			return nil, errors.New("not a well formed JSON array")
		}
	}
	if types != nil && len(raw) != len(types) {
		return nil, fmt.Errorf("the method takes %d, the command has %d", len(types), len(raw))
	}

	args := make([]*ua.Variant, 0, len(raw))
	for i, el := range raw {
		var typeID uint32
		if i < len(types) {
			typeID = types[i]
		}
		if typeID != 0 {
			tv, handled, err := typedArgument(el, typeID)
			if err != nil {
				return nil, fmt.Errorf("argument %d: %w", i, err)
			}
			if handled {
				args = append(args, tv)
				continue
			}
		}
		v, err := untypedArgument(el)
		if err != nil {
			return nil, fmt.Errorf("argument %d: %w", i, err)
		}
		args = append(args, v)
	}
	return args, nil
}

// maxExactInteger is the largest magnitude a float64 holds exactly.
const maxExactInteger = 1 << 53

// untypedArgument types one JSON element from what it looks like.
func untypedArgument(el any) (*ua.Variant, error) {
	switch t := el.(type) {
	case bool:
		return ua.NewVariant(t)
	case string:
		return ua.NewVariant(t)
	case json.Number:
		if n, err := strconv.ParseInt(t.String(), 10, 64); err == nil {
			return ua.NewVariant(n)
		}
		if n, err := strconv.ParseUint(t.String(), 10, 64); err == nil {
			return ua.NewVariant(n)
		}
		if !strings.ContainsAny(t.String(), ".eE") {
			return nil, fmt.Errorf("%v does not fit a 64-bit integer", t)
		}
		f, err := t.Float64()
		if err != nil {
			return nil, err
		}
		if f == math.Trunc(f) && math.Abs(f) <= maxExactInteger {
			return ua.NewVariant(int64(f))
		}
		return ua.NewVariant(f)
	}
	return nil, fmt.Errorf("%v is not a number, a boolean or a string", el)
}

// exactInteger converts an integer written as one, without the detour
// through float64 that loses the low digits above 2^53. done is false when
// text is not a plain integer.
func exactInteger(text string, typeID uint32) (v *ua.Variant, done bool, err error) {
	bits := map[uint32]int{id.SByte: 8, id.Byte: 8, id.Int16: 16, id.UInt16: 16,
		id.Int32: 32, id.UInt32: 32, id.Int64: 64, id.UInt64: 64}[typeID]
	if bits == 0 || text == "" || strings.ContainsAny(text, ".eE") {
		return nil, false, nil
	}
	var x any
	switch typeID {
	case id.SByte, id.Int16, id.Int32, id.Int64:
		n, err := strconv.ParseInt(text, 10, bits)
		if err != nil {
			return nil, true, err
		}
		switch typeID {
		case id.SByte:
			x = int8(n)
		case id.Int16:
			x = int16(n)
		case id.Int32:
			x = int32(n)
		default:
			x = n
		}
	default:
		n, err := strconv.ParseUint(text, 10, bits)
		if err != nil {
			return nil, true, err
		}
		switch typeID {
		case id.Byte:
			x = uint8(n)
		case id.UInt16:
			x = uint16(n)
		case id.UInt32:
			x = uint32(n)
		default:
			x = n
		}
	}
	v, err = ua.NewVariant(x)
	return v, true, err
}

// typedArgument converts one JSON element to the built-in type with the given
// namespace-0 id. handled is false for types this does not cover.
func typedArgument(el any, typeID uint32) (v *ua.Variant, handled bool, err error) {
	text := ""
	switch t := el.(type) {
	case json.Number:
		text = t.String()
	case string:
		text = t
	case float64:
		text = strconv.FormatFloat(t, 'f', -1, 64)
	}
	num := func() (float64, error) {
		switch el.(type) {
		case json.Number, string:
			f, err := strconv.ParseFloat(text, 64)
			if err == nil && (math.IsNaN(f) || math.IsInf(f, 0)) {
				err = fmt.Errorf("%v is not a finite number", el)
			}
			return f, err
		}
		switch t := el.(type) {
		case float64:
			return t, nil
		case bool:
			if t {
				return 1, nil
			}
			return 0, nil
		}
		return 0, fmt.Errorf("%v is not a number", el)
	}
	if typeID == id.Boolean {
		var b bool
		switch t := el.(type) {
		case bool:
			b = t
		default:
			switch text {
			case "0", "false":
			case "1", "true":
				b = true
			default:
				return nil, true, fmt.Errorf("%v is not a boolean (true, false, 0 or 1)", el)
			}
		}
		v, err = ua.NewVariant(b)
		return v, true, err
	}
	if typeID == id.String {
		s, isString := el.(string)
		if !isString {
			s = fmt.Sprint(el)
		}
		v, err = ua.NewVariant(s)
		return v, true, err
	}
	if typeID == id.ByteString {
		s, isString := el.(string)
		if !isString {
			return nil, true, fmt.Errorf("%v is not a base64 string", el)
		}
		b, derr := base64.StdEncoding.DecodeString(s)
		if derr != nil {
			return nil, true, derr
		}
		v, err = ua.NewVariant(b)
		return v, true, err
	}

	switch typeID {
	case id.SByte, id.Byte, id.Int16, id.UInt16, id.Int32, id.UInt32, id.Int64, id.UInt64, id.Float, id.Double:
	default:
		return nil, false, nil
	}
	if v, done, err := exactInteger(text, typeID); done {
		return v, true, err
	}
	f, nerr := num()
	if nerr != nil {
		return nil, true, nerr
	}
	if typeID != id.Float && typeID != id.Double && math.Abs(f) > maxExactInteger {
		return nil, true, fmt.Errorf("%v must be written as a plain integer", el)
	}
	switch typeID {
	case id.SByte:
		v, err = variantOf(toInteger[int8](f, "SByte", -128, 128))
	case id.Byte:
		v, err = variantOf(toInteger[uint8](f, "Byte", 0, 256))
	case id.Int16:
		v, err = variantOf(toInteger[int16](f, "Int16", -32768, 32768))
	case id.UInt16:
		v, err = variantOf(toInteger[uint16](f, "UInt16", 0, 65536))
	case id.Int32:
		v, err = variantOf(toInteger[int32](f, "Int32", -2147483648, 2147483648))
	case id.UInt32:
		v, err = variantOf(toInteger[uint32](f, "UInt32", 0, 4294967296))
	case id.Int64:
		v, err = variantOf(toInteger[int64](f, "Int64", -9223372036854775808, 9223372036854775808))
	case id.UInt64:
		v, err = variantOf(toInteger[uint64](f, "UInt64", 0, 18446744073709551616))
	case id.Float:
		v, err = variantOf(toFloat32(f))
	case id.Double:
		v, err = ua.NewVariant(f)
	}
	return v, true, err
}

// writeValue converts the command to the type the node expects and writes
// it to the Value attribute.
func writeValue(ctx, term context.Context, collCmds *mongo.Collection, conn *OPCUAConnection, cli *opcua.Client, doc bson.M, address, asdu string, value float64, valueString string) {
	docID := doc["_id"]
	nodeID, err := ua.ParseNodeID(address)
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Type conversion error! %v", conn.Name, err)
		conn.secCommandRefused(kindCmdObjectUnknown, doc, "the command's address is not a valid node id", "")
		cancelCommand(ctx, collCmds, docID, "type conversion error")
		return
	}

	variant, reason, err := commandVariant(asdu, value, valueString)
	if reason != "" {
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - %s", conn.Name, reason)
		conn.secCommandRefused(kindCmdWrongType, doc, "command not sent: "+reason, "")
		cancelCommand(ctx, collCmds, docID, reason)
		return
	}
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Type conversion error! %v", conn.Name, err)
		conn.secCommandRefused(kindCmdWrongType, doc, "command not sent: the value does not convert to "+asdu, "")
		cancelCommand(ctx, collCmds, docID, "type conversion error")
		return
	}
	// No branch matched the ASDU: refuse rather than write a null value.
	if variant == nil {
		jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Unsupported command ASDU '%s', ignoring.", conn.Name, asdu)
		conn.secCommandRefused(kindCmdWrongType, doc, "command not sent: unsupported command type "+asdu, "")
		cancelCommand(ctx, collCmds, docID, "unsupported command type")
		return
	}

	if commandExpired(conn, doc) {
		cancelCommand(ctx, collCmds, docID, "expired")
		return
	}

	if !stillOwned(term) {
		cancelNotActive(ctx, collCmds, conn, docID)
		return
	}

	jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Writing node...", conn.Name)

	writeCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	resp, err := cli.Write(writeCtx, &ua.WriteRequest{
		NodesToWrite: []*ua.WriteValue{{
			NodeID:      nodeID,
			AttributeID: ua.AttributeIDValue,
			// deviation D7: only the value bit is set. The C# driver also
			// sends the status code and both timestamps, which many servers
			// reject with BadWriteNotSupported.
			Value: &ua.DataValue{EncodingMask: ua.DataValueValue, Value: variant},
		}},
	})

	ok := false
	resultDescription := "no result returned"
	switch {
	case err != nil:
		resultDescription = err.Error()
		conn.secCommandFailed(doc, "Write", err)
	case len(resp.Results) > 0:
		resultDescription = statusCodeName(resp.Results[0])
		ok = statusIsGood(resp.Results[0])
		conn.secCommandAnswer(doc, "Write", resp.Results[0])
	}

	jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Address: %s value: %v valueString: %s - Command delivered - %s",
		conn.Name, address, value, valueString, resultDescription)

	ackCommand(ctx, collCmds, docID, ok, resultDescription)
}

// commandVariant converts a queued command to the OPC UA type named by its
// ASDU. A non-empty reason means the command must be cancelled with that
// exact cancelReason.
func commandVariant(asdu string, value float64, valueString string) (v *ua.Variant, reason string, err error) {
	// An ASDU with exactly one '[' names an array type, e.g. "double[]".
	if strings.Count(asdu, "[") == 1 {
		return arrayVariant(asdu, valueString)
	}

	// Integer commands are rounded half to even and refused when they do not
	// fit the type, like .NET's Convert.ToXxx; see commandconv.go.
	switch strings.ToLower(strings.TrimSpace(asdu)) {
	case "boolean":
		v, err = ua.NewVariant(value != 0.0)
	case "sbyte":
		v, err = variantOf(toInteger[int8](value, "SByte", -128, 128))
	case "byte":
		v, err = variantOf(toInteger[uint8](value, "Byte", 0, 256))
	case "int16":
		v, err = variantOf(toInteger[int16](value, "Int16", -32768, 32768))
	case "uint16":
		v, err = variantOf(toInteger[uint16](value, "UInt16", 0, 65536))
	case "integer", "int32":
		v, err = variantOf(toInteger[int32](value, "Int32", -2147483648, 2147483648))
	case "uint32":
		v, err = variantOf(toInteger[uint32](value, "UInt32", 0, 4294967296))
	case "int64":
		v, err = variantOf(toInteger[int64](value, "Int64", -9223372036854775808, 9223372036854775808))
	case "uint64":
		v, err = variantOf(toInteger[uint64](value, "UInt64", 0, 18446744073709551616))
	case "float":
		v, err = variantOf(toFloat32(value))
	case "double":
		v, err = ua.NewVariant(value)
	case "datetime":
		// Acquisition publishes datetimes as Unix milliseconds; convert
		// back the same way.
		v, err = variantOf(toDateTime(value))
	case "string":
		v, err = ua.NewVariant(valueString)
	case "xmlelement":
		v, err = ua.NewVariant(ua.XMLElement(valueString))
	case "bytestring", "localizedtext", "qualifiedname", "nodeid", "guid", "expandednodeid":
		// deviation D34: sent as the type the ASDU names, in the textual form
		// acquisition publishes (base64, "ns:Name", a node id string). A
		// String variant is refused by servers with BadTypeMismatch.
		v, err = stringFamilyVariant(strings.ToLower(strings.TrimSpace(asdu)), valueString)
	case "extensionobject", "numericrange", "variant", "diagnosticinfo", "datavalue":
		// There is no way to build these from a plain number or string.
		return nil, "", fmt.Errorf("writing complex type '%s' is not supported", asdu)
	}
	return v, "", err
}

// stringFamilyVariant builds the variant of a scalar whose command value is a
// string: the inverse of what convertOPCValue publishes.
func stringFamilyVariant(asdu, s string) (*ua.Variant, error) {
	switch asdu {
	case "bytestring":
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return nil, fmt.Errorf("not valid base64: %w", err)
		}
		return ua.NewVariant(b)
	case "nodeid":
		n, err := ua.ParseNodeID(s)
		if err != nil {
			return nil, err
		}
		return ua.NewVariant(n)
	case "expandednodeid":
		n, err := ua.ParseNodeID(s)
		if err != nil {
			return nil, err
		}
		return ua.NewVariant(ua.NewExpandedNodeID(n, "", 0))
	case "guid":
		g := ua.NewGUID(s)
		if g == nil {
			return nil, fmt.Errorf("%q is not a GUID", s)
		}
		return ua.NewVariant(g)
	case "localizedtext":
		return ua.NewVariant(&ua.LocalizedText{EncodingMask: ua.LocalizedTextText, Text: s})
	default: // qualifiedname, published as "ns:Name" (just "Name" for ns 0)
		ns, name := uint16(0), s
		if i := strings.Index(s, ":"); i > 0 {
			if n, err := strconv.ParseUint(s[:i], 10, 16); err == nil {
				ns, name = uint16(n), s[i+1:]
			}
		}
		return ua.NewVariant(&ua.QualifiedName{NamespaceIndex: ns, Name: name})
	}
}

// arrayVariant converts a JSON array in valueString to an array of the
// element type named by the ASDU.
func arrayVariant(asdu, valueString string) (*ua.Variant, string, error) {
	if valueString == "" {
		return nil, "empty array json error", nil
	}
	raw, ok := decodeJSONArray(valueString)
	if !ok {
		return nil, "array invalid json format error", nil
	}

	elemType := strings.ToLower(strings.TrimSpace(strings.Split(asdu, "[")[0]))

	// Integer elements must be plain in-range integers and are never
	// rounded; see signedArray.
	var x any
	var err error
	switch elemType {
	case "datetime":
		// parity: array elements are ISO-8601 strings here, while a scalar
		// datetime travels as Unix milliseconds.
		a := make([]time.Time, len(raw))
		for i := range raw {
			s, isString := raw[i].(string)
			if !isString {
				return nil, "", fmt.Errorf("element %d of the array is %T, not a timestamp", i, raw[i])
			}
			t, perr := time.Parse(time.RFC3339Nano, s)
			if perr != nil {
				return nil, "", perr
			}
			a[i] = t
		}
		x = a
	case "int16":
		x, err = signedArray[int16](raw, 16, "Int16")
	case "uint16":
		x, err = unsignedArray[uint16](raw, 16, "UInt16")
	case "int32", "integer":
		x, err = signedArray[int32](raw, 32, "Int32")
	case "uint32":
		x, err = unsignedArray[uint32](raw, 32, "UInt32")
	case "int64":
		x, err = signedArray[int64](raw, 64, "Int64")
	case "uint64":
		x, err = unsignedArray[uint64](raw, 64, "UInt64")
	case "float":
		x, err = floatArray[float32](raw, 32, "Float")
	case "double":
		x, err = floatArray[float64](raw, 64, "Double")
	case "boolean":
		a := make([]bool, len(raw))
		for i := range raw {
			b, isBool := raw[i].(bool)
			if !isBool {
				return nil, "", fmt.Errorf("element %d of the array is %T, not a boolean", i, raw[i])
			}
			a[i] = b
		}
		x = a
	case "string", "bytestring", "localizedtext", "qualifiedname",
		"nodeid", "guid", "expandednodeid", "xmlelement":
		a := make([]string, len(raw))
		for i := range raw {
			s, isString := raw[i].(string)
			if !isString {
				return nil, "", fmt.Errorf("element %d of the array is %T, not a string", i, raw[i])
			}
			a[i] = s
		}
		x = a
	default:
		return nil, "", fmt.Errorf("unsupported array type: %s", elemType)
	}
	if err != nil {
		return nil, "", err
	}
	v, err := ua.NewVariant(x)
	return v, "", err
}

// commandExpired reports (and logs) a command that is older than its expiry
// at the moment of dispatch.
func commandExpired(conn *OPCUAConnection, doc bson.M) bool {
	age := time.Since(jsmongo.GetTime(doc, "timeTag"))
	if age <= commandExpiry {
		return false
	}
	jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - Address %s Command Timeout Expired before dispatch, %v Seconds old",
		conn.Name, jsmongo.GetString(doc, "protocolSourceObjectAddress", ""), age.Seconds())
	conn.secCommandRefused(kindCmdStaleTime, doc,
		fmt.Sprintf("command older than its expiry (%.0f s) at dispatch, not sent", age.Seconds()), "")
	return true
}

// cancelNotActive refuses a command whose node lost the active role after
// taking it (deviation D43).
func cancelNotActive(ctx context.Context, collCmds *mongo.Collection, conn *OPCUAConnection, docID any) {
	jslog.Log(jslog.LevelNoLog, "MongoDB CMD CS - %s - command not sent, this node is no longer the active one", conn.Name)
	cancelCommand(ctx, collCmds, docID, "node no longer active")
}

// cancelCommand marks a command refused before it reached the server.
func cancelCommand(ctx context.Context, collCmds *mongo.Collection, docID any, reason string) {
	if err := jscommands.Cancel(ctx, collCmds, docID, reason); err != nil {
		jslog.Log(jslog.LevelDetailed, "MongoDB CMD CS - cancel update: %v", err)
	}
}

// ackCommand records the outcome of a command that reached the server.
func ackCommand(ctx context.Context, collCmds *mongo.Collection, docID any, ok bool, resultDescription string) {
	if err := jscommands.Ack(ctx, collCmds, docID, ok, resultDescription); err != nil {
		jslog.Log(jslog.LevelDetailed, "MongoDB CMD CS - ack update: %v", err)
	}
}
