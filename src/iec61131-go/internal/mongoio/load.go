/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package mongoio

import (
	"context"
	"strings"

	"iec61131-go/internal/project"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// TagRef is a realtimeData tag found by name.
type TagRef struct {
	ID   any
	Tag  string
	Type string
}

// ResolveTags finds tags by name. Names not found are absent from the map.
func ResolveTags(ctx context.Context, rt *mongo.Collection, names []string) (map[string]TagRef, error) {
	out := map[string]TagRef{}
	if len(names) == 0 {
		return out, nil
	}
	uniq := map[string]bool{}
	var list []string
	for _, n := range names {
		if !uniq[n] {
			uniq[n] = true
			list = append(list, n)
		}
	}
	for start := 0; start < len(list); start += ChunkSize {
		end := min(start+ChunkSize, len(list))
		cur, err := rt.Find(ctx, bson.M{"tag": bson.M{"$in": list[start:end]}}, options.Find().SetProjection(bson.M{"_id": 1, "tag": 1, "type": 1}))
		if err != nil {
			return nil, err
		}
		for cur.Next(ctx) {
			var doc bson.M
			if err := cur.Decode(&doc); err != nil {
				cur.Close(ctx)
				return nil, err
			}
			t := jsmongo.GetString(doc, "tag", "")
			out[t] = TagRef{ID: doc["_id"], Tag: t, Type: jsmongo.GetString(doc, "type", "")}
		}
		err = cur.Err()
		cur.Close(ctx)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ConnTag is a tag of the PLC connection itself: an output (supervised) or
// a setpoint command tag.
type ConnTag struct {
	ID      any
	Tag     string
	Type    string
	Origin  string // supervised or command
	Address string // variable path
	Value   float64
	String  string
	// SupervisedOfCommand links a command tag to its read-back.
	SupervisedOfCommand any
}

// LoadConnTags reads the tags whose protocolSourceConnectionNumber is the
// connection's, keyed by origin.
func LoadConnTags(ctx context.Context, rt *mongo.Collection, connNumber int) (supervised, commands []ConnTag, err error) {
	cur, err := rt.Find(ctx, bson.M{
		"protocolSourceConnectionNumber": jsmongo.AddrMatch(connNumber),
		"origin":                         bson.M{"$in": bson.A{"supervised", "command"}},
	}, options.Find().SetProjection(bson.M{
		"_id": 1, "tag": 1, "type": 1, "origin": 1, "protocolSourceObjectAddress": 1,
		"value": 1, "valueString": 1, "supervisedOfCommand": 1,
	}))
	if err != nil {
		return nil, nil, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var doc bson.M
		if err := cur.Decode(&doc); err != nil {
			return nil, nil, err
		}
		t := ConnTag{
			ID:                  doc["_id"],
			Tag:                 jsmongo.GetString(doc, "tag", ""),
			Type:                jsmongo.GetString(doc, "type", ""),
			Origin:              jsmongo.GetString(doc, "origin", ""),
			Address:             strings.TrimSpace(jsmongo.ToString(doc["protocolSourceObjectAddress"])),
			Value:               jsmongo.GetDouble(doc, "value", 0),
			String:              jsmongo.GetString(doc, "valueString", ""),
			SupervisedOfCommand: doc["supervisedOfCommand"],
		}
		method, isMethod := strings.CutPrefix(t.Address, project.MethodAddressPrefix)
		isMethod = isMethod && t.Origin == "command" && project.ValidMethodName(method)
		if t.Address == "" || !(project.ValidVariablePath(t.Address) || IsDiagAddress(t.Address) || isMethod) {
			continue
		}
		if t.Origin == "command" {
			commands = append(commands, t)
		} else {
			supervised = append(supervised, t)
		}
	}
	return supervised, commands, cur.Err()
}

// IsDiagAddress reports whether an address names a diagnostic ("$scanAvgMs").
func IsDiagAddress(a string) bool {
	return strings.HasPrefix(a, "$") && len(a) > 1 && project.ValidVariablePath(a[1:]) && !strings.ContainsAny(a, ".[")
}
