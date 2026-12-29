/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package manager runs a TELEGRAF driver instance: it arbitrates the active
// node, takes an ownership generation, serves the listeners, keeps the
// telegraf child and writes the statistics.
package manager

import (
	"errors"
	"fmt"

	"github.com/riclolsen/json-scada/src/go-common/jsmodel"

	"go.mongodb.org/mongo-driver/v2/bson"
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
