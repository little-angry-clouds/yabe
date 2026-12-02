//go:build integration

package collector

import (
	"context"
	"database/sql"
	"os"
	"sort"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

// The tests need a PostgreSQL server: set YABE_TEST_DATABASE_URL, for example
// postgres://postgres:x@127.0.0.1:5432/postgres?sslmode=disable. Each test works in its own schema.
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("YABE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("YABE_TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1) // one connection keeps the search_path of the test schema
	t.Cleanup(func() { _ = db.Close() })
	mustExec(t, db, `DROP SCHEMA IF EXISTS yabe_test CASCADE; CREATE SCHEMA yabe_test; SET search_path TO yabe_test`)
	t.Cleanup(func() { _, _ = db.Exec(`DROP SCHEMA yabe_test CASCADE`) })
	// Minimal subset of the Bacula catalog schema that the exporter reads.
	mustExec(t, db, `
CREATE TABLE client (clientid serial PRIMARY KEY, name text);
CREATE TABLE job (jobid serial PRIMARY KEY, name text, type char(1), level char(1), clientid int,
  jobstatus char(1), schedtime timestamp, starttime timestamp, endtime timestamp, jobbytes bigint, jobfiles bigint);
INSERT INTO client(name) VALUES ('web-fd'), ('db-fd')`)
	return db
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}

func addJob(t *testing.T, db *sql.DB, name, typ, level string, client int, status, start, end string) {
	t.Helper()
	endv := any(nil)
	if end != "" {
		endv = end
	}
	mustExec(t, db, `INSERT INTO job(name,type,level,clientid,jobstatus,schedtime,starttime,endtime,jobbytes,jobfiles)
	  VALUES ($1,$2,$3,$4,$5,$6,$6,$7,100,10)`, name, typ, level, client, status, start, endv)
}

func TestSQLStoreLastRuns(t *testing.T) {
	db := testDB(t)
	addJob(t, db, "web", "B", "F", 1, "T", "2026-12-01 01:00", "2026-12-01 02:00")
	addJob(t, db, "web", "B", "I", 1, "E", "2026-12-02 01:00", "2026-12-02 01:05") // latest: failed
	addJob(t, db, "db", "B", "F", 2, "T", "2026-12-01 03:00", "2026-12-01 04:00")
	addJob(t, db, "db", "B", "I", 2, "R", "2026-12-02 03:00", "")                      // latest: running
	addJob(t, db, "restore", "R", "F", 1, "T", "2026-12-02 05:00", "2026-12-02 05:01") // not a backup

	runs, err := SQLStore{DB: db}.LastRuns(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("got %d runs, want 2 (restore jobs are excluded): %+v", len(runs), runs)
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].Job < runs[j].Job })
	if r := runs[0]; r.Job != "db" || r.Status != "R" || !r.Running || r.Level != "I" {
		t.Errorf("db: got %+v, want a running incremental job", r)
	}
	if r := runs[1]; r.Job != "web" || r.Status != "E" || r.Running || r.Level != "I" {
		t.Errorf("web: got %+v, want a failed, finished incremental job", r)
	}
}

func TestSQLStoreLastSuccesses(t *testing.T) {
	db := testDB(t)
	addJob(t, db, "web", "B", "F", 1, "T", "2026-12-01 01:00", "2026-12-01 02:00")
	addJob(t, db, "web", "B", "I", 1, "E", "2026-12-02 01:00", "2026-12-02 01:05") // failure does not count
	addJob(t, db, "db", "B", "I", 2, "W", "2026-12-02 03:00", "2026-12-02 03:30")  // warnings count as success
	addJob(t, db, "never", "B", "F", 2, "E", "2026-12-02 06:00", "2026-12-02 06:01")

	got, err := SQLStore{DB: db}.LastSuccesses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]time.Time{
		"web": time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC),
		"db":  time.Date(2026, 12, 2, 3, 30, 0, 0, time.UTC),
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want only %d jobs (a job that never succeeded has no entry)", got, len(want))
	}
	for _, s := range got {
		if !s.EndTime.Equal(want[s.Job]) {
			t.Errorf("%s: got %v, want %v", s.Job, s.EndTime, want[s.Job])
		}
	}
}
