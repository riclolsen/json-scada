package serverapp

import "testing"

type stopRecorder struct{ stopped, started bool }

func (s *stopRecorder) Start() { s.started = true }

func (s *stopRecorder) Stop() { s.stopped = true }

func TestDeactivate(t *testing.T) {
	for _, keep := range []bool{false, true} {
		s := &stopRecorder{}
		deactivate([]*stopRecorder{s}, keep)
		if s.stopped == keep {
			t.Errorf("keep %v: stopped %v", keep, s.stopped)
		}
	}
}

func TestStartStandby(t *testing.T) {
	for _, keep := range []bool{false, true} {
		s := &stopRecorder{}
		startStandby([]*stopRecorder{s}, keep)
		if s.started != keep {
			t.Errorf("keep %v: started %v", keep, s.started)
		}
	}
}
