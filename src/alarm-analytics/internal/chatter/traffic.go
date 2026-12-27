package chatter

import "github.com/riclolsen/json-scada/src/go-common/jsscan"

// Traffic turns the growing counters of the driver gates into the changes
// since the last look.
type Traffic struct{ seen map[int]jsscan.Count }

// Changes returns the new changes of every point the gates report. Counters
// that started again, after a driver restart, count from zero. Those of a
// point that is missing for a while are compared when it is back.
func (t *Traffic) Changes(now map[int]jsscan.Count) map[int]int {
	out := make(map[int]int, len(now))
	if t.seen == nil {
		t.seen = map[int]jsscan.Count{}
	}
	for id, c := range now {
		n := c.Changes
		if old, ok := t.seen[id]; ok && old.Since.Equal(c.Since) {
			n = max(0, n-old.Changes)
		}
		out[id], t.seen[id] = int(n), c
	}
	return out
}
