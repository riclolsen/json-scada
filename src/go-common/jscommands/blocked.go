/*
 * Shared {json:scada} driver support library, in Go.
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

package jscommands

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// The operator's command blocking, for the server drivers. The rule is the
// one of server_realtime_auth (command-guard.js): a command is refused when
// its point, or the supervised point it acts on, has commandBlocked true or a
// blocking annotation. What the operator blocked on the HMI must not be
// operated by a control centre either.

// Reasons a blocked command is refused for, as told in logs and security
// events.
const (
	ReasonBlocked           = "command blocked by the operator"
	ReasonBlockedSupervised = "command blocked by the operator (supervised point)"
	ReasonBlockUnreadable   = "the command's blocking could not be read from the database"
)

// BlockedReadTimeout bounds the reads of a blocking check: a master is
// waiting for the answer.
const BlockedReadTimeout = 5 * time.Second

var blockedProjection = bson.M{"commandBlocked": 1, "annotation": 1, "supervisedOfCommand": 1}

// BlockedByOperator is the blocking rule for one point.
func BlockedByOperator(commandBlocked bool, annotation string) bool {
	return commandBlocked || strings.TrimSpace(annotation) != ""
}

func docBlocked(doc bson.M) bool {
	return BlockedByOperator(jsmongo.GetBool(doc, "commandBlocked", false), jsmongo.GetString(doc, "annotation", ""))
}

// BlockedReason tells why a command must be refused because of operator
// blocking, or "" when it may go on. command is the command point as just read
// from rt (realtimeData). A supervised point that cannot be read refuses the
// command, one that does not exist does not.
func BlockedReason(ctx context.Context, rt *mongo.Collection, command bson.M) string {
	if docBlocked(command) {
		return ReasonBlocked
	}
	sup := jsmongo.GetDouble(command, "supervisedOfCommand", 0)
	if sup == 0 {
		return ""
	}
	doc, err := readBlocking(ctx, rt, sup)
	switch {
	case errors.Is(err, mongo.ErrNoDocuments):
		return ""
	case err != nil:
		return ReasonBlockUnreadable
	case docBlocked(doc):
		return ReasonBlockedSupervised
	}
	return ""
}

// BlockedReasonOfPoint is BlockedReason for a server that keeps its command
// points in memory: the point pointKey is read again, so a blocking set after
// it was loaded counts.
func BlockedReasonOfPoint(ctx context.Context, rt *mongo.Collection, pointKey any) string {
	doc, err := readBlocking(ctx, rt, pointKey)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "the command point no longer exists"
	}
	if err != nil {
		return ReasonBlockUnreadable
	}
	return BlockedReason(ctx, rt, doc)
}

func readBlocking(ctx context.Context, rt *mongo.Collection, id any) (bson.M, error) {
	tctx, cancel := context.WithTimeout(ctx, BlockedReadTimeout)
	defer cancel()
	// from the primary: a secondary may not have a blocking set just now
	primary := rt.Clone(options.Collection().SetReadPreference(readpref.Primary()))
	var doc bson.M
	err := primary.FindOne(tctx, bson.M{"_id": id}, options.FindOne().SetProjection(blockedProjection)).Decode(&doc)
	return doc, err
}
