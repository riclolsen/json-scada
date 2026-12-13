/*
 * IEC 60870-5-101/104 protocol drivers for {json:scada} - decode tests
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 */

package conv

import (
	"net"
	"testing"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
)

var decodeParams = asdu.Params{CauseSize: 2, CommonAddrSize: 2, InfoObjAddrSize: 3, InfoObjTimeZone: time.UTC}

// captureLink is an asdu.Connect keeping the last ASDU sent on it, encoded
// and decoded as the wire would.
type captureLink struct{ last *asdu.ASDU }

func (c *captureLink) Params() *asdu.Params     { return &decodeParams }
func (c *captureLink) UnderlyingConn() net.Conn { return nil }
func (c *captureLink) Send(a *asdu.ASDU) error {
	data, err := a.MarshalBinary()
	if err != nil {
		return err
	}
	b := asdu.NewEmptyASDU(&decodeParams)
	if err := b.UnmarshalBinary(data); err != nil {
		return err
	}
	c.last = b
	return nil
}

// confirmation builds a command with the given builder and turns it into its
// activation confirmation (positive or negative).
func confirmation(t *testing.T, negative bool, build func(c asdu.Connect, coa asdu.CauseOfTransmission) error) *asdu.ASDU {
	t.Helper()
	l := &captureLink{}
	if err := build(l, asdu.CauseOfTransmission{Cause: asdu.Activation}); err != nil {
		t.Fatal(err)
	}
	l.last.Coa.Cause = asdu.ActivationCon
	l.last.Coa.IsNegative = negative
	return l.last
}

func TestDecodeSelectConfirmations(t *testing.T) {
	const ca, ioa = 7, 1234
	builders := map[asdu.TypeID]func(sel bool) func(asdu.Connect, asdu.CauseOfTransmission) error{
		asdu.C_SC_NA_1: func(sel bool) func(asdu.Connect, asdu.CauseOfTransmission) error {
			return func(c asdu.Connect, coa asdu.CauseOfTransmission) error {
				return asdu.SingleCmd(c, asdu.C_SC_NA_1, coa, ca, asdu.SingleCommandInfo{Ioa: ioa, Value: true,
					Qoc: asdu.QualifierOfCommand{InSelect: sel}})
			}
		},
		asdu.C_SE_NA_1: func(sel bool) func(asdu.Connect, asdu.CauseOfTransmission) error {
			return func(c asdu.Connect, coa asdu.CauseOfTransmission) error {
				return asdu.SetpointCmdNormal(c, asdu.C_SE_NA_1, coa, ca, asdu.SetpointCommandNormalInfo{Ioa: ioa, Value: 100,
					Qos: asdu.QualifierOfSetpointCmd{InSelect: sel}})
			}
		},
		asdu.C_SE_TB_1: func(sel bool) func(asdu.Connect, asdu.CauseOfTransmission) error {
			return func(c asdu.Connect, coa asdu.CauseOfTransmission) error {
				return asdu.SetpointCmdScaled(c, asdu.C_SE_TB_1, coa, ca, asdu.SetpointCommandScaledInfo{Ioa: ioa, Value: -5,
					Qos: asdu.QualifierOfSetpointCmd{InSelect: sel}, Time: time.Now()})
			}
		},
		asdu.C_SE_NC_1: func(sel bool) func(asdu.Connect, asdu.CauseOfTransmission) error {
			return func(c asdu.Connect, coa asdu.CauseOfTransmission) error {
				return asdu.SetpointCmdFloat(c, asdu.C_SE_NC_1, coa, ca, asdu.SetpointCommandFloatInfo{Ioa: ioa, Value: 1.5,
					Qos: asdu.QualifierOfSetpointCmd{InSelect: sel}})
			}
		},
	}
	wantVal := map[asdu.TypeID]float64{asdu.C_SC_NA_1: 1, asdu.C_SE_NA_1: 100, asdu.C_SE_TB_1: -5, asdu.C_SE_NC_1: 1.5}
	for typ, b := range builders {
		want := SelectConfirm{Ca: ca, Ioa: ioa, Type: typ, Value: wantVal[typ]}
		// positive select confirmation: chases the execute, no ack yet
		res := Decode(confirmation(t, false, b(true)), 3)
		if len(res.Selects) != 1 || res.Selects[0] != want || len(res.Acks) != 0 {
			t.Fatalf("%v positive select: selects %v acks %v", typ, res.Selects, res.Acks)
		}
		// negative select confirmation: the command failed, the pending
		// execute is dropped
		res = Decode(confirmation(t, true, b(true)), 3)
		if len(res.Selects) != 0 || len(res.SelectsRefused) != 1 || res.SelectsRefused[0] != want ||
			len(res.Acks) != 1 || res.Acks[0].Ack {
			t.Fatalf("%v negative select: selects %v refused %v acks %v", typ, res.Selects, res.SelectsRefused, res.Acks)
		}
		// execute confirmation: acknowledged with its full address and type
		res = Decode(confirmation(t, false, b(false)), 3)
		if len(res.Selects) != 0 || len(res.Acks) != 1 {
			t.Fatalf("%v execute: selects %v acks %v", typ, res.Selects, res.Acks)
		}
		a := res.Acks[0]
		if !a.Ack || a.Term || a.ConnNumber != 3 || a.CommonAddress != ca || a.ObjectAddress != ioa || a.TypeID != int(typ) {
			t.Fatalf("%v execute ack %+v", typ, a)
		}
	}
}

func TestDecodeTermination(t *testing.T) {
	p := confirmation(t, false, func(c asdu.Connect, coa asdu.CauseOfTransmission) error {
		return asdu.SingleCmd(c, asdu.C_SC_NA_1, coa, 1, asdu.SingleCommandInfo{Ioa: 10, Value: true})
	})
	p.Coa.Cause = asdu.ActivationTerm
	res := Decode(p, 1)
	if len(res.Acks) != 1 || !res.Acks[0].Term || !res.Acks[0].Ack {
		t.Fatalf("termination acks %+v", res.Acks)
	}
}
