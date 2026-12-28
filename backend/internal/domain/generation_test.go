package domain

import (
	"errors"
	"testing"
	"time"
)

func TestGeneration_LastRunIsLostOnlyWhenItCannotAnswer(t *testing.T) {
	for name, tt := range map[string]struct {
		status GenerationStatus
		runs   int
		age    time.Duration
		left   time.Duration
		err    error
	}{
		"first run is recent":   {GenerationRunning, 1, time.Second, LongestRun - time.Second, nil},
		"last run is recent":    {GenerationRunning, 2, time.Second, LongestRun - time.Second, ErrStillRunning},
		"last run is too old":   {GenerationRunning, 2, LongestRun, 0, ErrNoRunsLeft},
		"clock went back":       {GenerationRunning, 2, -time.Hour, 0, ErrNoRunsLeft},
		"queued has no run yet": {GenerationQueued, 0, time.Second, 0, nil},
	} {
		t.Run(name, func(t *testing.T) {
			now := time.Now()
			started := now.Add(-tt.age)
			g, err := RestoreGeneration(GenerationState{Status: tt.status, Runs: tt.runs, RunStarted: &started})
			if err != nil {
				t.Fatal(err)
			}
			if got := g.RunLeft(now); got != tt.left {
				t.Errorf("%v left, want %v", got, tt.left)
			}
			if err := g.StartRun(now); !errors.Is(err, tt.err) {
				t.Errorf("%v, want %v", err, tt.err)
			}
		})
	}
}
