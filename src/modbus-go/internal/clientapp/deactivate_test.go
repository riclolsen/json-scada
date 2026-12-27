package clientapp

import "testing"

type termConn struct {
	ManagedConnection
	revoked, stopped, started bool
}

func (c *termConn) Start()  { c.started = true }
func (c *termConn) Revoke() { c.revoked = true }
func (c *termConn) Stop()   { c.stopped = true }

func TestDeactivate(t *testing.T) {
	for _, keep := range []bool{false, true} {
		c := &termConn{}
		deactivate([]ManagedConnection{c}, keep)
		if !c.revoked || c.stopped == keep {
			t.Errorf("keep %v: revoked %v, stopped %v", keep, c.revoked, c.stopped)
		}
	}
}

func TestStartStandby(t *testing.T) {
	for _, keep := range []bool{false, true} {
		c := &termConn{}
		startStandby([]ManagedConnection{c}, keep)
		if c.started != keep {
			t.Errorf("keep %v: started %v", keep, c.started)
		}
	}
}
