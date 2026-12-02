package collector

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

type fakeStore struct {
	runs      []LastRun
	successes []LastSuccess
	err       error
}

func (f fakeStore) LastRuns(context.Context) ([]LastRun, error)          { return f.runs, f.err }
func (f fakeStore) LastSuccesses(context.Context) ([]LastSuccess, error) { return f.successes, f.err }

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestCollect(t *testing.T) {
	start := time.Unix(1700000000, 0)
	end := time.Unix(1699990000, 0)
	c := New(fakeStore{
		runs:      []LastRun{{Job: "backup-web", Client: "web-fd", Level: "I", Status: "E", StartTime: start, Bytes: 10, Files: 2}},
		successes: []LastSuccess{{Job: "backup-web", Client: "web-fd", EndTime: end}},
	}, time.Second, quiet)

	want := `
# HELP bacula_job_last_run_info Level and status of the latest run of a job (value is always 1). Status is the Bacula JobStatus code: T OK, W OK with warnings, E/e/f error, A canceled, I incomplete.
# TYPE bacula_job_last_run_info gauge
bacula_job_last_run_info{client="web-fd",job="backup-web",level="I",status="E"} 1
# HELP bacula_job_last_success_timestamp_seconds End time of the latest successful run (status T or W) of a job, in Unix seconds. Absent when the job never succeeded.
# TYPE bacula_job_last_success_timestamp_seconds gauge
bacula_job_last_success_timestamp_seconds{client="web-fd",job="backup-web"} 1.69999e+09
# HELP bacula_job_running 1 if the latest run of a job is still running.
# TYPE bacula_job_running gauge
bacula_job_running{client="web-fd",job="backup-web"} 0
# HELP bacula_up 1 if the last query to the Bacula catalog succeeded.
# TYPE bacula_up gauge
bacula_up 1
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want),
		"bacula_job_last_run_info", "bacula_job_last_success_timestamp_seconds", "bacula_job_running", "bacula_up"); err != nil {
		t.Fatal(err)
	}
}

func TestCollectCatalogError(t *testing.T) {
	c := New(fakeStore{err: errors.New("down")}, time.Second, quiet)
	want := `
# HELP bacula_up 1 if the last query to the Bacula catalog succeeded.
# TYPE bacula_up gauge
bacula_up 0
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want)); err != nil {
		t.Fatal(err)
	}
}

func TestCollectInvalidUTF8DoesNotPanic(t *testing.T) {
	c := New(fakeStore{
		runs: []LastRun{{Job: "caf\xe9", Client: "web", Level: "F", Status: "T", StartTime: time.Unix(1, 0)}},
	}, time.Second, quiet)
	if got := testutil.CollectAndCount(c, "bacula_job_last_run_info"); got != 1 {
		t.Fatalf("got %d series, want 1 with the label made valid", got)
	}
}
