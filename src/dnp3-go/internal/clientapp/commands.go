/*
 * DNP3 Client Protocol driver for {json:scada}, in Go.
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

// The commandsQueue watcher and command dispatch. Ports of processMongoCmd()
// and executeCommand().

package clientapp

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"dnp3-go/internal/dnp3sec"
	"dnp3-go/internal/dnp3util"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	dnp3 "github.com/dscsystems/go-dnp3"
	"github.com/dscsystems/go-dnp3/master"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// CommandExpiry is how old a queued command may be and still be executed.
const CommandExpiry = jscommands.DefaultExpiry

// commandsLoop watches commandsQueue for inserts and dispatches each one.
//
// The resume token is kept across reconnections so that a command inserted
// during a MongoDB outage is still delivered; the C++ driver restarts the
// stream from "now" and loses it (deviation D9).
func (e *Engine) commandsLoop(ctx context.Context) {
	var resumeToken bson.Raw

	for ctx.Err() == nil {
		cli, err := jsmongo.Connect(e.cfg)
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "Exception Mongo CMD: %v", err)
			sleepCtx(ctx, 3*time.Second)
			continue
		}
		coll := cli.Database(e.cfg.MongoDatabaseName).Collection(jsmongo.CommandsQueueCollectionName)
		rt := cli.Database(e.cfg.MongoDatabaseName).Collection(jsmongo.RealtimeDataCollectionName)

		pipeline := jscommands.InsertOnlyPipeline()
		// MaxAwaitTime bounds each empty getMore, so the loop below wakes
		// regularly to save the post-batch resume token while idle.
		opts := options.ChangeStream().SetMaxAwaitTime(time.Second)
		if len(resumeToken) > 0 {
			opts.SetResumeAfter(resumeToken)
		}

		stream, err := coll.Watch(ctx, pipeline, opts)
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "Exception Mongo CMD: %v", err)
			_ = cli.Disconnect(context.Background())
			// A resume token can go stale once its oplog entry ages out; drop
			// it so the next attempt starts fresh rather than failing forever.
			// Any other failure (the server unreachable, an election) keeps it,
			// so the commands inserted meanwhile are still delivered.
			if resumeTokenLost(err) {
				resumeToken = nil
			}
			sleepCtx(ctx, 3*time.Second)
			continue
		}

		// The token is saved after every batch, empty ones included, and from
		// the stream's opening: a stream that drops before its first command,
		// or after a long idle spell, then resumes from where it really was.
		saveToken := func() {
			if t := stream.ResumeToken(); len(t) > 0 {
				resumeToken = t
			}
		}
		saveToken()
		for ctx.Err() == nil {
			if !stream.TryNext(ctx) {
				if stream.Err() != nil {
					break
				}
				saveToken()
				continue
			}
			saveToken()
			var change struct {
				FullDocument bson.M `bson:"fullDocument"`
			}
			if err := stream.Decode(&change); err != nil {
				jslog.Log(jslog.LevelDetailed, "Mongo CMD: cannot decode change: %v", err)
				continue
			}
			if change.FullDocument != nil {
				e.executeCommand(ctx, coll, rt, change.FullDocument)
			}
		}
		if err := stream.Err(); err != nil && ctx.Err() == nil {
			jslog.Log(jslog.LevelNoLog, "Exception Mongo CMD: %v", err)
			if resumeTokenLost(err) {
				resumeToken = nil
			}
		}
		_ = stream.Close(context.Background())
		_ = cli.Disconnect(context.Background())
		sleepCtx(ctx, 3*time.Second)
	}
}

// MongoDB error codes meaning a change stream cannot resume from its token:
// ChangeStreamHistoryLost and ChangeStreamFatalError.
const (
	codeChangeStreamHistoryLost = 286
	codeChangeStreamFatalError  = 280
)

// resumeTokenLost reports whether a change stream error means its resume token
// can no longer be used, as opposed to a transient failure to reach MongoDB.
func resumeTokenLost(err error) bool {
	var se mongo.ServerError
	if !errors.As(err, &se) {
		return false
	}
	return se.HasErrorCode(codeChangeStreamHistoryLost) ||
		se.HasErrorCode(codeChangeStreamFatalError) ||
		se.HasErrorLabel("NonResumableChangeStreamError")
}

// executeCommand validates a queued command and issues it. rt is the
// realtimeData collection, for the unnecessary-command check.
func (e *Engine) executeCommand(ctx context.Context, coll, rt *mongo.Collection, cmd bson.M) {
	if !e.redundancy.Active() {
		return
	}
	id, ok := cmd["_id"]
	if !ok {
		return
	}

	connNumber := jsmongo.GetInt(cmd, "protocolSourceConnectionNumber", 0)
	conn := e.connByNumber(connNumber)
	if conn == nil {
		// The change stream sees every command in the queue, including those of other
		// drivers and instances. A connection this driver does not own is not ours to
		// cancel: just log it, as the other {json:scada} drivers do.
		jslog.Log(jslog.LevelDetailed, "Mongo CMD: connection %d not handled by this driver, ignoring command", connNumber)
		return
	}
	group := jsmongo.GetInt(cmd, "protocolSourceCommonAddress", 0)
	variation := jsmongo.GetInt(cmd, "protocolSourceASDU", 0)
	address, addressOK := commandAddress(cmd)
	// refuse cancels a command the driver does not send and reports why.
	refuse := func(reason, kind, why string) {
		conn.Sec.Refused(kind, cmd, why, group, variation, address)
		cancelCommand(ctx, coll, id, reason)
	}

	session := conn.Session()
	switch {
	case session == nil:
		cancelCommand(ctx, coll, id, "connection_not_found")
		return
	case !conn.Connected():
		cancelCommand(ctx, coll, id, "not_connected")
		return
	case !conn.CommandsEnabled:
		refuse("cmds_disabled", dnp3sec.KindCmdRejected, "commands are disabled on the connection")
		return
	}
	ts := jsmongo.GetTime(cmd, "timeTag")
	if ts.IsZero() {
		// Without it the command's age is unknown: it could be any age.
		refuse("invalid_timetag", dnp3sec.KindCmdRejected, "the command has no valid timeTag")
		return
	}
	if time.Since(ts) > CommandExpiry {
		conn.Sec.Stale(cmd, ts, group, variation, address)
		cancelCommand(ctx, coll, id, "expired")
		return
	}

	if !addressOK {
		// Narrowing to 16 bits would wrap onto a different point: a command
		// for 65541 would operate point 5. A missing, non-numeric or
		// fractional address would likewise land on point 0 or a neighbour.
		refuse("invalid_address", dnp3sec.KindCmdRejected,
			"object address missing, not an integer or outside 0..65535")
		return
	}
	index := uint16(address)
	useSBO := jsmongo.GetBool(cmd, "protocolSourceCommandUseSBO", false)
	value, valueOK := commandValue(cmd, group == dnp3util.GroupCROBCommand)
	if !valueOK && (group == dnp3util.GroupCROBCommand || group == dnp3util.GroupAnalogOutputBlock) {
		refuse("invalid_value", dnp3sec.KindCmdRejected,
			"value missing or not a finite number, or not 0 or 1 for a digital command")
		return
	}
	duration := jsmongo.GetInt(cmd, "protocolSourceCommandDuration", 0)

	var command master.Command
	switch group {
	case dnp3util.GroupCROBCommand:
		command = master.CROB(index, dnp3util.CROBFor(duration, value))
	case dnp3util.GroupAnalogOutputBlock:
		var ok bool
		command, ok = analogOutput(index, variation, value)
		if !ok {
			// A plain conversion would wrap: 40000 sent as g41v2 operates
			// -25536. A setpoint the variation cannot carry is refused.
			jslog.Log(jslog.LevelBasic, "%s - Setpoint %v does not fit g41v%d; command refused",
				conn.Name, value, variation)
			refuse("value_out_of_range", dnp3sec.KindCmdWrongType, "the setpoint does not fit its variation")
			return
		}
	default:
		refuse("unsupported_group", dnp3sec.KindCmdWrongType,
			"the command's group (protocolSourceCommonAddress) is neither 12 (CROB) nor 41 (analog output)")
		return
	}

	name := conn.Name

	// The request methods block until the outstation answers, so commands run
	// off the change stream, which is never held up. They run one at a time per
	// connection, in the order they were queued: two commands to one point must
	// leave it in the state of the second.
	conn.commands.run(func() {
		// A command that waited behind a slow one may have expired meanwhile.
		if time.Since(ts) > CommandExpiry {
			conn.Sec.Stale(cmd, ts, group, variation, address)
			cancelCommandOwn(e, id, "expired")
			return
		}
		jslog.Log(jslog.LevelBasic, "%s - Issuing command %s useSBO=%v", name, command, useSBO)
		conn.Sec.Command(rt, cmd, value, group == dnp3util.GroupCROBCommand, group, variation, address)
		// a file transfer owns the session: the command does not wait for it
		if e.files != nil && e.files.Interrupt(connNumber) {
			jslog.Log(jslog.LevelBasic, "%s - File transfer interrupted by the command", name)
		}

		// The deadline of the command itself: past it the library sends
		// nothing more, neither a queued request nor the OPERATE after a
		// slow SELECT.
		cctx, cancel := context.WithDeadline(context.Background(), ts.Add(CommandExpiry))
		defer cancel()
		// a time tag in the future must not extend the wait without bound
		cctx, cancelMax := context.WithTimeout(cctx, 60*time.Second)
		defer cancelMax()

		var (
			res master.CommandResult
			err error
		)
		if useSBO {
			res, err = session.SelectAndOperate(cctx, command)
		} else {
			res, err = session.DirectOperate(cctx, command)
		}

		ok, description := describeResult(res, err)
		jslog.Log(jslog.LevelBasic, "%s - Command result: %s", name, description)
		conn.Sec.Answer(cmd, res.Statuses, group, variation, address)
		ackCommand(context.Background(), e, id, ok, description)
	})
}

// commandRunner runs a connection's commands one after another, in the order
// they were handed to it, without blocking the caller. Its goroutine exists
// only while there is work.
type commandRunner struct {
	mu      sync.Mutex
	pending []func()
	running bool
}

func (r *commandRunner) run(f func()) {
	r.mu.Lock()
	r.pending = append(r.pending, f)
	if r.running {
		r.mu.Unlock()
		return
	}
	r.running = true
	r.mu.Unlock()

	go func() {
		for {
			r.mu.Lock()
			if len(r.pending) == 0 {
				r.running = false
				r.mu.Unlock()
				return
			}
			next := r.pending[0]
			r.pending[0] = nil
			r.pending = r.pending[1:]
			r.mu.Unlock()
			next()
		}
	}()
}

// analogOutput builds the analog output block a variation asks for, reporting
// false when the value cannot be represented in it. The integer variations
// truncate a fraction, as the C++ driver did.
func analogOutput(index uint16, variation int, value float64) (master.Command, bool) {
	if math.IsNaN(value) {
		return master.Command{}, false
	}
	switch variation {
	case 1:
		if value < math.MinInt32 || value >= math.MaxInt32+1 {
			return master.Command{}, false
		}
		return master.AnalogOutputInt32(index, int32(value)), true
	case 2:
		if value < math.MinInt16 || value >= math.MaxInt16+1 {
			return master.Command{}, false
		}
		return master.AnalogOutputInt16(index, int16(value)), true
	case 4:
		if math.IsInf(value, 0) {
			return master.Command{}, false
		}
		return master.AnalogOutputFloat64(index, value), true
	default:
		// Variation 3 and anything unrecognised: single precision, as the C++
		// driver's final fall-through does.
		if math.Abs(value) > math.MaxFloat32 {
			return master.Command{}, false
		}
		return master.AnalogOutputFloat32(index, float32(value)), true
	}
}

// validPointIndex reports whether an object address fits the 16-bit point
// index the requests this driver sends carry.
func validPointIndex(address int) bool {
	return address >= 0 && address <= 0xFFFF
}

// commandAddress reads a command's protocolSourceObjectAddress, reporting
// false unless it is present, numeric, integral and a valid point index. The
// int returned is for reporting only when the address is not valid.
func commandAddress(cmd bson.M) (int, bool) {
	v, ok := cmd["protocolSourceObjectAddress"]
	if !ok || v == nil {
		return -1, false
	}
	if _, isBool := v.(bool); isBool {
		// ToFloat reads true and false as 1 and 0: not an address.
		return -1, false
	}
	f := jsmongo.ToFloat(v, math.NaN())
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 0 || f > 0xFFFF {
		return -1, false
	}
	address := int(f)
	return address, validPointIndex(address)
}

// commandValue reads a command's value, reporting false unless it is present
// and a finite number; a digital command takes only 0 and 1 (or a boolean).
// Reading anything else as a number would operate the point.
func commandValue(cmd bson.M, digital bool) (float64, bool) {
	v := cmd["value"]
	if _, isBool := v.(bool); isBool && !digital {
		return 0, false
	}
	f := jsmongo.ToFloat(v, math.NaN())
	if math.IsNaN(f) || math.IsInf(f, 0) || (digital && f != 0 && f != 1) {
		return 0, false
	}
	return f, true
}

// describeResult maps a command outcome onto the result vocabulary the C++
// driver writes, so operator screens matching those strings keep matching.
//
// A rejected command additionally carries the DNP3 status in parentheses after
// the legacy prefix (deviation D10).
func describeResult(res master.CommandResult, err error) (bool, string) {
	if err == nil {
		return true, "SUCCESS"
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		// Not confirmed in time. A request already on the wire may still
		// have operated.
		return false, "FAILURE_COMMAND_EXPIRED"
	case errors.Is(err, dnp3.ErrTimeout):
		return false, "FAILURE_RESPONSE_TIMEOUT"
	case errors.Is(err, dnp3.ErrTaskFailed):
		return false, "FAILURE_START_TIMEOUT"
	case errors.Is(err, dnp3.ErrNoConnection), errors.Is(err, dnp3.ErrClosed):
		return false, "FAILURE_NO_COMMS"
	case errors.Is(err, dnp3.ErrMalformed), errors.Is(err, dnp3.ErrBadConfig):
		return false, "FAILURE_MESSAGE_FORMAT_ERROR"
	}
	// A non-zero command status is reported by CommandResult.Err(), which is
	// the error returned when the exchange itself succeeded.
	for _, s := range res.Statuses {
		if !s.OK() {
			return false, "FAILURE_BAD_RESPONSE (" + s.String() + ")"
		}
	}
	if len(res.Statuses) > 0 {
		return false, "FAILURE_BAD_RESPONSE"
	}
	return false, "UNKNOWN"
}

// cancelCommand records why a command was not issued.
func cancelCommand(ctx context.Context, coll *mongo.Collection, id any, reason string) {
	if err := jscommands.Cancel(ctx, coll, id, reason); err != nil {
		jslog.Log(jslog.LevelDetailed, "cancelCommand error: %v", err)
	}
}

// cancelCommandOwn is cancelCommand for a command runner, which outlives the
// change stream's client and so opens its own, as ackCommand does.
func cancelCommandOwn(e *Engine, id any, reason string) {
	cli, err := jsmongo.Connect(e.cfg)
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "cancelCommand error: %v", err)
		return
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cancelCommand(ctx, cli.Database(e.cfg.MongoDatabaseName).
		Collection(jsmongo.CommandsQueueCollectionName), id, reason)
}

// ackCommand records the outcome of a command that was issued.
//
// It opens its own client: the change-stream cursor blocks the one the watcher
// owns, and a mongo.Client is cheap to create next to the round trip a DNP3
// command has just taken.
func ackCommand(ctx context.Context, e *Engine, id any, ok bool, description string) {
	cli, err := jsmongo.Connect(e.cfg)
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "ackCommand error: %v", err)
		return
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()

	coll := cli.Database(e.cfg.MongoDatabaseName).
		Collection(jsmongo.CommandsQueueCollectionName)
	if err := jscommands.Ack(ctx, coll, id, ok, description); err != nil {
		jslog.Log(jslog.LevelNoLog, "ackCommand error: %v", err)
	}
}
