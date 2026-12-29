package jobs

import (
	"testing"
	"time"
)

func TestComputeQueueETAsCumulative(t *testing.T) {
	now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	started := now.Add(-30 * time.Second)

	running := &Job{
		ID:             "run",
		Status:         StatusRunning,
		StartedAt:      started,
		TotalBytes:     1_000_000,
		DoneBytes:      500_000,
		TotalFiles:     100,
		DoneFiles:      50,
		ETABytesPerSec: 30_000,
		ETAFilesPerSec: 5,
	}
	queued := &Job{
		ID:         "q1",
		Status:     StatusQueued,
		TotalBytes: 600_000,
		TotalFiles: 60,
	}
	queued2 := &Job{
		ID:         "q2",
		Status:     StatusQueued,
		TotalBytes: 300_000,
		TotalFiles: 30,
	}

	etas := ComputeQueueETAs([]*Job{running, queued, queued2}, now)
	if etas["run"] == "" || etas["run"] == "—" {
		t.Fatalf("running ETA = %q, want positive duration", etas["run"])
	}
	if etas["q1"] == "" || etas["q1"] == "—" {
		t.Fatalf("queued ETA = %q, want cumulative estimate", etas["q1"])
	}
	dRun, err := time.ParseDuration(etas["run"])
	if err != nil {
		t.Fatalf("parse running: %v", err)
	}
	dQ1, err := time.ParseDuration(etas["q1"])
	if err != nil {
		t.Fatalf("parse q1: %v", err)
	}
	dQ2, err := time.ParseDuration(etas["q2"])
	if err != nil {
		t.Fatalf("parse q2: %v", err)
	}
	if dQ1 <= dRun {
		t.Fatalf("q1 ETA %v should exceed running remain %v", dQ1, dRun)
	}
	if dQ2 <= dQ1 {
		t.Fatalf("q2 ETA %v should exceed q1 ETA %v", dQ2, dQ1)
	}
}

func TestComputeQueueETAsScanningShowsDash(t *testing.T) {
	now := time.Now()
	etas := ComputeQueueETAs([]*Job{{ID: "s", Status: StatusScanning}}, now)
	if etas["s"] != "—" {
		t.Fatalf("scanning ETA = %q, want —", etas["s"])
	}
}

func TestFormatETADurationZeroPads(t *testing.T) {
	for secs, want := range map[float64]string{0: "0s", 9: "9s", 65: "1m05s", 3665: "1h01m05s", -1: "—"} {
		if got := formatETADuration(secs); got != want {
			t.Errorf("formatETADuration(%v) = %q, want %q", secs, got, want)
		}
	}
}

func TestQueueETA(t *testing.T) {
	now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	running := func() *Job {
		return &Job{
			ID: "run", Type: TypeCopy, Status: StatusRunning, StartedAt: now.Add(-100 * time.Second),
			TotalBytes: 2000, DoneBytes: 1000, ETABytesPerSec: 10, TotalsComplete: true,
		}
	}
	queued := &Job{ID: "q", Type: TypeCopy, Status: StatusQueued, TotalBytes: 1500, TotalsComplete: true}
	unknown := &Job{ID: "u", Type: TypeCopy, Status: StatusQueued}
	done := &Job{ID: "d", Type: TypeCopy, Status: StatusCompleted, TotalBytes: 9000}
	tests := []struct {
		name string
		jobs []*Job
		want string
	}{
		{"empty", nil, "—"},
		{"only finished", []*Job{done}, "—"},
		{"one job", []*Job{running(), done}, "1m40s"},
		{"adds the queued job", []*Job{running(), queued}, "4m10s"},
		{"unknown size makes a lower bound", []*Job{running(), queued, unknown}, "4m10s+"},
		{"nothing known", []*Job{unknown}, "—"},
	}
	for _, tc := range tests {
		if got := QueueETA(tc.jobs, now); got != tc.want {
			t.Errorf("%s: QueueETA = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFormatETACompact(t *testing.T) {
	const hour, day = 3600, 86400
	for secs, want := range map[float64]string{
		0: "0s", 59.9: "59s", 245: "4m05s", 3599: "59m59s", 2*hour + 14*60 + 9: "2h14m",
		100*hour - 1: "99h59m", 100 * hour: "4d04h", 100*day - 1: "99d23h", 1e30: "99d+",
	} {
		got := formatETACompact(secs)
		if got != want {
			t.Errorf("formatETACompact(%v) = %q, want %q", secs, got, want)
		}
		if len(got) > QueueETAMaxWidth {
			t.Errorf("formatETACompact(%v) = %q is wider than %d", secs, got, QueueETAMaxWidth)
		}
	}
}
