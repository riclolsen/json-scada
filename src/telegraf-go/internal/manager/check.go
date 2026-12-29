/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package manager runs a TELEGRAF driver instance. For now it only checks the
// instance and its connections.
package manager

import (
	"context"
	"errors"
	"fmt"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/mapping"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// CheckInstance validates the instance document for this node.
func CheckInstance(doc bson.M, nodeName string) error {
	inst := jsmodel.InstanceFromDoc(doc)
	if !inst.Enabled {
		return errors.New("the instance is disabled")
	}
	if !jsmodel.NodeAllowed(inst, nodeName) {
		return fmt.Errorf("node %q is not allowed by the instance", nodeName)
	}
	if inst.KeepProtocolRunningWhileInactive {
		return errors.New("keepProtocolRunningWhileInactive must be false")
	}
	return nil
}

// Check reads the instance and its connections and logs what is wrong. It
// returns an error when the instance or any enabled connection is invalid.
func Check(ctx context.Context, db *mongo.Database, instance int, nodeName string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var inst bson.M
	err := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName).
		FindOne(ctx, jsmodel.InstanceFilter(mapping.DriverName, instance)).Decode(&inst)
	if err != nil {
		return fmt.Errorf("instance %d of %s: %w", instance, mapping.DriverName, err)
	}
	if err := CheckInstance(inst, nodeName); err != nil {
		return err
	}

	cur, err := db.Collection(jsmongo.ProtocolConnectionsCollectionName).Find(ctx, bson.M{
		"protocolDriver":               mapping.DriverName,
		"protocolDriverInstanceNumber": instance,
	})
	if err != nil {
		return err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return err
	}
	conns, listener, errs := config.ParseInstance(docs)
	for _, c := range conns {
		jslog.Log(jslog.LevelNoLog, "Config - Connection %d %q: %s, %d mapping rule(s)",
			c.Number, c.Name, c.Options.Mode, len(c.Options.Mapping.Rules))
		if c.Options.Mode == config.External && !c.Open() {
			jslog.Log(jslog.LevelNoLog, "Config - Connection %d: the route stays closed without a user name and password", c.Number)
		}
	}
	if listener != nil {
		jslog.Log(jslog.LevelNoLog, "Config - External listener: %s", listener.Bind)
	}
	for _, e := range errs {
		jslog.Log(jslog.LevelNoLog, "Config - Error: %v", e)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d configuration error(s)", len(errs))
	}
	if len(conns) == 0 {
		jslog.Log(jslog.LevelNoLog, "Config - No enabled connections")
	}
	return nil
}
