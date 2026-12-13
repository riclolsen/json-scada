/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package retainstore keeps a PLC resource's retained state (setpoints,
// VAR RETAIN locals, retained state variables) in the iec61131Retain
// collection, one document per connection, so it survives restarts and is
// what the other node of a redundant pair loads when it takes over.
package retainstore

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/joyautomation/nautilus/retain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Timeout bounds each load and save.
const Timeout = 5 * time.Second

// Store is a retain.Store on MongoDB. Saves are guarded by a sequence
// number, so a node that lost the active role (and did not reload) cannot
// overwrite what the new active node saved: its save fails with
// retain.ErrConflict.
type Store struct {
	Coll        *mongo.Collection
	ConnNumber  int
	ProjectName string
	NodeName    string

	mu  sync.Mutex
	seq int64
}

var _ retain.Store = (*Store)(nil)

// SetProjectName changes the project name recorded with the next saves.
func (s *Store) SetProjectName(name string) {
	s.mu.Lock()
	s.ProjectName = name
	s.mu.Unlock()
}

type doc struct {
	ID          int       `bson:"_id"`
	ProjectName string    `bson:"projectName"`
	SavedAt     time.Time `bson:"savedAt"`
	SavedBy     string    `bson:"savedBy"`
	Seq         int64     `bson:"seq"`
	State       bson.Raw  `bson:"state"`
}

// Kind names the store in nautilus logs.
func (s *Store) Kind() string { return "mongodb" }

// Load reads the retained state. A connection that never saved loads an
// empty state, as the retain.Store contract requires.
func (s *Store) Load() (retain.State, error) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	var d doc
	err := s.Coll.FindOne(ctx, bson.M{"_id": s.ConnNumber}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		s.mu.Lock()
		s.seq = 0
		s.mu.Unlock()
		return retain.State{}, nil
	}
	if err != nil {
		return retain.State{}, err
	}
	var st retain.State
	if len(d.State) > 0 {
		j, err := bson.MarshalExtJSON(d.State, false, false)
		if err != nil {
			return retain.State{}, err
		}
		if err := json.Unmarshal(j, &st); err != nil {
			return retain.State{}, err
		}
	}
	s.mu.Lock()
	s.seq = d.Seq
	s.mu.Unlock()
	return st, nil
}

// Save writes the state if nobody else saved since this store last loaded
// or saved; otherwise it returns retain.ErrConflict.
func (s *Store) Save(st retain.State) error {
	j, err := json.Marshal(st)
	if err != nil {
		return err
	}
	var state bson.M
	if err := bson.UnmarshalExtJSON(j, false, &state); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	set := bson.M{"$set": bson.M{
		"projectName": s.ProjectName,
		"savedAt":     time.Now(),
		"savedBy":     s.NodeName,
		"seq":         s.seq + 1,
		"state":       state,
	}}
	var res *mongo.UpdateResult
	if s.seq == 0 {
		// first save: create the document unless someone else already did
		res, err = s.Coll.UpdateOne(ctx, bson.M{"_id": s.ConnNumber, "seq": bson.M{"$in": bson.A{0, nil}}}, set, options.UpdateOne().SetUpsert(true))
		if mongo.IsDuplicateKeyError(err) {
			return retain.ErrConflict
		}
	} else {
		res, err = s.Coll.UpdateOne(ctx, bson.M{"_id": s.ConnNumber, "seq": s.seq}, set)
	}
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 && res.UpsertedCount == 0 {
		return retain.ErrConflict
	}
	s.seq++
	return nil
}
