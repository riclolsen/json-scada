/*
 * IEC 60870-5-101/104 server drivers for {json:scada} - command confirmation relay
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * A forwarded command is confirmed to the master with the answer of the
 * source (the RTU or IED behind the client driver): ACT_CON positive only when
 * the source confirmed it, negative when the source refused it, the client could not send it, or no answer came
 * in time; ACT_TERM when the source terminated it.
 */

package srvapp

import (
	"context"
	"errors"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// CommandConfirmTimeout is how long a forwarded command waits for the
// source's confirmation before the master gets a negative one. The client
// refuses a command queued more than 10 s ago, so this is a little longer.
var CommandConfirmTimeout = 12 * time.Second

// CommandTermTimeout is how long a confirmed command waits for the source's
// termination (as the client's AckWindow). Without one, none is sent.
var CommandTermTimeout = 2 * time.Minute

// commandPoll is how often the queued command is read while waiting.
var commandPoll = 100 * time.Millisecond

// confirmingDrivers are the client drivers that record the source's answer on
// the commandsQueue entry (ack, cancelReason). A command to any other driver
// is confirmed when it is queued, as before.
var confirmingDrivers = map[string]bool{
	"IEC60870-5-104": true,
	"IEC60870-5-101": true,
	"IEC60870-5-103": true,
	"DNP3":           true,
	"IEC61850":       true,
}

// selectPassDrivers are the client drivers that can send a select alone
// (protocolSourceCommandSelectOnly) and record the RTU's answer to it.
var selectPassDrivers = map[string]bool{
	"IEC60870-5-104": true,
	"IEC60870-5-101": true,
}

// sourceDriver returns the client driver of connection connNumber, "" when
// there is no such connection, and an error when it cannot be read.
func (e *Engine) sourceDriver(connNumber int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var c struct {
		ProtocolDriver string `bson:"protocolDriver"`
	}
	err := e.DB().Collection(jsmongo.ProtocolConnectionsCollectionName).FindOne(ctx,
		bson.M{"protocolConnectionNumber": connNumber},
		options.FindOne().SetProjection(bson.M{"protocolDriver": 1})).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return c.ProtocolDriver, nil
}

type cmdOutcome int

const (
	cmdWaiting   cmdOutcome = iota
	cmdConfirmed            // ACT_CON +
	cmdRefused              // ACT_CON - (refused by the source)
	cmdCancelled            // ACT_CON - (not sent to the source)
)

// confirmationOf reads the state of a queued command: its confirmation, and
// its termination (term is nil while there is none).
func confirmationOf(doc bson.M) (out cmdOutcome, reason string, term *bool) {
	if t, ok := doc["actTerm"].(bool); ok {
		term = &t
	}
	if r, ok := doc["cancelReason"].(string); ok {
		return cmdCancelled, r, term
	}
	if a, ok := doc["ack"].(bool); ok {
		if a {
			return cmdConfirmed, "", term
		}
		return cmdRefused, "", term
	}
	return cmdWaiting, "", term
}

// relayConfirmation waits for the answer of the source to the command queued
// as id and sends it to the master (pack is the master's command, a copy).
// For a select, onSelect records it once the RTU confirmed it (before the
// master gets ACT_CON); a select has no termination.
func (e *Engine) relayConfirmation(srv *Conn, replyTo asdu.Connect, pack *asdu.ASDU, id any, tag string, ioa int, onSelect func()) {
	conName := srv.Cfg.Name + " - "
	coll := e.DB().Collection(jsmongo.CommandsQueueCollectionName)
	start := time.Now()
	confirmed := false
	for {
		if confirmed {
			time.Sleep(5 * commandPoll) // a termination is less urgent
		} else {
			time.Sleep(commandPoll)
		}
		var doc bson.M
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := coll.FindOne(ctx, bson.M{"_id": id}, options.FindOne().SetProjection(
			bson.M{"ack": 1, "cancelReason": 1, "actTerm": 1})).Decode(&doc)
		cancel()
		if err == nil {
			out, reason, term := confirmationOf(doc)
			if !confirmed {
				switch out {
				case cmdCancelled:
					e.negativeCon(replyTo, pack)
					jslog.Log(jslog.LevelBasic, "%s  %s Obj Address %d (%s) not sent to the source: %s, negative confirmation",
						conName, pack.Type.String(), ioa, tag, reason)
					return
				case cmdRefused:
					e.negativeCon(replyTo, pack)
					jslog.Log(jslog.LevelBasic, "%s  %s Obj Address %d (%s) refused by the source, negative confirmation",
						conName, pack.Type.String(), ioa, tag)
					return
				case cmdConfirmed:
					if onSelect != nil {
						onSelect()
						e.positiveCon(replyTo, pack)
						jslog.Log(jslog.LevelBasic, "%s  %s Obj Address %d (%s) select confirmed by the source after %v",
							conName, pack.Type.String(), ioa, tag, time.Since(start).Round(time.Millisecond))
						return
					}
					e.positiveCon(replyTo, pack)
					confirmed = true
					jslog.Log(jslog.LevelBasic, "%s  %s Obj Address %d (%s) confirmed by the source after %v",
						conName, pack.Type.String(), ioa, tag, time.Since(start).Round(time.Millisecond))
				}
			}
			if confirmed && term != nil {
				pack.Coa.IsNegative = !*term
				_ = pack.SendReplyMirror(e.reply(replyTo), asdu.ActivationTerm)
				pack.Coa.IsNegative = false
				jslog.Log(jslog.LevelBasic, "%s  %s Obj Address %d (%s) terminated by the source (positive: %v)",
					conName, pack.Type.String(), ioa, tag, *term)
				return
			}
		}
		if !confirmed && time.Since(start) >= CommandConfirmTimeout {
			e.negativeCon(replyTo, pack)
			jslog.Log(jslog.LevelBasic, "%s  %s Obj Address %d (%s) no confirmation from the source in %v, negative confirmation",
				conName, pack.Type.String(), ioa, tag, CommandConfirmTimeout)
			return
		}
		if confirmed && time.Since(start) >= CommandTermTimeout {
			return // the source sent no termination: none is sent
		}
	}
}
