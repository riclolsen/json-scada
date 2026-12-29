/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"telegraf-go/internal/mapping"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// What writing a sample would meet.
const (
	Existing = "existing" // a point takes it
	Proposed = "new"      // a point would be created, if creation is on
	Conflict = "conflict" // no point can take it
)

// Proposal is what writing a sample would do.
type Proposal struct {
	Outcome string
	Tag     string // of the point that takes it, or would be created
	Reason  string
	Groups  []string
}

// Inspect tells what writing the samples would meet, and which bound
// addresses are not among them. It only reads. The store must be one of its
// own, not one that collects.
func (s *Store) Inspect(ctx context.Context, samples []mapping.Sample) ([]Proposal, []string, error) {
	if err := s.Load(ctx); err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	out := make([]Proposal, 0, len(samples))
	for _, v := range samples {
		seen[v.Address] = true
		doc := s.document(v, 0)
		p := Proposal{Outcome: Proposed, Tag: v.Tag, Groups: []string{
			jsmongo.GetString(doc, "group1", ""), jsmongo.GetString(doc, "group2", ""), jsmongo.GetString(doc, "group3", ""),
		}}
		bound, ok := s.points[v.Address]
		switch {
		case s.refused[v.Address] != "":
			p.Outcome, p.Reason = Conflict, s.refused[v.Address]
		case ok:
			var d bson.M
			err := s.coll.FindOne(ctx, bson.M{"_id": bound.id}, options.FindOne().SetProjection(bson.M{
				"tag": 1, "group1": 1, "group2": 1, "group3": 1,
			})).Decode(&d)
			if err != nil {
				return nil, nil, err
			}
			p.Outcome, p.Tag = Existing, jsmongo.GetString(d, "tag", "")
			p.Groups = []string{jsmongo.GetString(d, "group1", ""), jsmongo.GetString(d, "group2", ""), jsmongo.GetString(d, "group3", "")}
			if bound.typ != v.Type {
				p.Outcome, p.Reason = Conflict, fmt.Sprintf("the point is %s and the value %s", bound.typ, v.Type)
			}
		case len(v.Address) > maxAddress:
			p.Outcome, p.Reason = Conflict, "the address is too long"
		default:
			var d bson.M
			err := s.coll.FindOne(ctx, bson.M{"tag": v.Tag}, options.FindOne().SetProjection(bson.M{"_id": 1})).Decode(&d)
			switch {
			case err == nil:
				p.Outcome, p.Reason = Conflict, "the tag name is used by another point"
			case !errors.Is(err, mongo.ErrNoDocuments):
				return nil, nil, err
			}
		}
		out = append(out, p)
	}
	var unseen []string
	for _, a := range slices.Sorted(maps.Keys(s.points)) {
		if !seen[a] {
			unseen = append(unseen, a)
		}
	}
	return out, unseen, nil
}
