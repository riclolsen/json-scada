/*
 * IEC 60870-5-101/104 protocol drivers for {json:scada} - counter interrogation
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * Answers a counter interrogation (C_CI_NA_1) with the integrated totals
 * mapped to the connection (destination ASDU 15 or 37).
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

package srvapp

import (
	"context"
	"sort"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
	"go.mongodb.org/mongo-driver/v2/bson"

	"iec60870-5/internal/conv"
	"iec60870-5/internal/model"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

func isCounterASDU(a int) bool { return a == 15 || a == 37 }

// counterInterrogation answers a counter interrogation with the integrated
// totals mapped to this connection at the requested common address. It
// reports false, having sent nothing, when the request is not one it can
// answer: a freeze or reset (the counters are the source's, not ours), no
// counter mapped, or a point mapped to the C_CI itself, which is forwarded.
func (e *Engine) counterInterrogation(srv *Conn, replyTo asdu.Connect, pack *asdu.ASDU, qcc asdu.QualifierCountCall) bool {
	if qcc.Freeze != asdu.QCCFrzRead || qcc.Request < asdu.QCCGroup1 || qcc.Request > asdu.QCCTotal || !e.IsMongoLive.Load() {
		return false
	}
	// general request: cause 37; groups 1 to 4: causes 38 to 41
	cause := asdu.RequestByGeneralCounter
	group := 0
	if qcc.Request != asdu.QCCTotal {
		group = int(qcc.Request)
		cause += asdu.Cause(group)
	}
	global := isGlobalCA(replyTo, pack.CommonAddr)
	ca := int(pack.CommonAddr)

	elem := bson.M{
		"protocolDestinationConnectionNumber": srv.Cfg.ProtocolConnectionNumber,
		"protocolDestinationASDU":             bson.M{"$in": bson.A{15, 37, "15", "37", int(pack.Type)}},
	}
	if !global {
		elem["protocolDestinationCommonAddress"] = jsmongo.AddrMatch(ca)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cur, err := e.DB().Collection(jsmongo.RealtimeDataCollectionName).Find(ctx,
		bson.M{"protocolDestinations": bson.M{"$elemMatch": elem}})
	if err != nil {
		jslog.Log(jslog.LevelBasic, "%s - Exception on Counter Interrogation: %s", srv.Cfg.Name, err.Error())
		return false
	}
	var list []model.RtDataPoint
	if err := cur.All(ctx, &list); err != nil {
		jslog.Log(jslog.LevelBasic, "%s - Exception on Counter Interrogation: %s", srv.Cfg.Name, err.Error())
		return false
	}

	type item struct {
		obj *conv.InfoObject
		ca  int
	}
	var items []item
	for i := range list {
		p := &list[i]
		for j := range p.ProtocolDestinations {
			d := &p.ProtocolDestinations[j]
			if int(d.ConnectionNumber) != int(srv.Cfg.ProtocolConnectionNumber) || (!global && int(d.CommonAddress) != ca) {
				continue
			}
			if int(d.ASDU) == int(pack.Type) {
				return false // the request itself is mapped to a command
			}
			if !isCounterASDU(int(d.ASDU)) || d.Group == -1 || (group != 0 && int(d.Group) != group) {
				continue
			}
			// 37 carries the time of the source, 15 none
			var tt *time.Time
			if int(d.ASDU) == 37 {
				tt = destTimeTag(p, d)
			}
			if obj := destInfoObj(p, d, int(d.ASDU), tt); obj != nil {
				items = append(items, item{obj, int(d.CommonAddress)})
			}
		}
	}
	if len(items) == 0 {
		return false
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.ca != b.ca {
			return a.ca < b.ca
		}
		if a.obj.TypeID != b.obj.TypeID {
			return a.obj.TypeID < b.obj.TypeID
		}
		return a.obj.Ioa < b.obj.Ioa
	})

	out := e.reply(replyTo)
	e.positiveCon(replyTo, pack)
	coa := asdu.CauseOfTransmission{Cause: cause}
	for start := 0; start < len(items); {
		end := start + 1
		for end < len(items) && items[end].ca == items[start].ca && items[end].obj.TypeID == items[start].obj.TypeID {
			end++
		}
		objs := make([]*conv.InfoObject, 0, end-start)
		for _, it := range items[start:end] {
			objs = append(objs, it.obj)
		}
		if err := conv.SendInfoBatch(out, coa, asdu.CommonAddr(items[start].ca), items[start].obj.TypeID, objs); err != nil {
			jslog.Log(jslog.LevelBasic, "%s - Error sending counters: %s", srv.Cfg.Name, err.Error())
		}
		start = end
	}
	_ = pack.SendReplyMirror(out, asdu.ActivationTerm)
	jslog.Log(jslog.LevelBasic, "%s - Counter interrogation, %d counters sent", srv.Cfg.Name, len(items))
	return true
}
