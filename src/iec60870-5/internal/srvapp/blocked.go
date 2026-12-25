/*
 * IEC 60870-5-101/104 server drivers for {json:scada} - operator blocking
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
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

package srvapp

import (
	"context"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"iec60870-5/internal/model"
)

// commandBlockedReason tells why a command to point must be refused because
// the operator blocked it on the HMI, or "" when it may go on.
func (e *Engine) commandBlockedReason(point *model.RtDataPoint) string {
	return jscommands.BlockedReasonOfPoint(context.Background(),
		e.DB().Collection(jsmongo.RealtimeDataCollectionName), point.ID)
}
