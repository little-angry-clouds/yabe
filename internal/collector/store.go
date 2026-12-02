// Package collector exposes the state of Bacula backup jobs as Prometheus metrics.
package collector

import (
	"context"
	"database/sql"
	"time"
)

// Terminal job statuses of Bacula, in the Status column of the Job table.
// Any other status (R running, C created, l despooling, ...) means the job is still running.
const (
	StatusOK          = "T" // terminated normally
	StatusOKWarnings  = "W" // terminated normally with warnings
	statusSuccessList = "'T','W'"
	statusTerminal    = "'T','W','E','e','f','A','I','D'"
)

// LastRun is the most recent run of a job on a client.
type LastRun struct {
	Job       string
	Client    string
	Level     string
	Status    string
	StartTime time.Time
	Bytes     int64
	Files     int64
	Running   bool
}

// LastSuccess is the end time of the most recent successful run of a job on a client.
type LastSuccess struct {
	Job     string
	Client  string
	EndTime time.Time
}

// Store reads the Bacula catalog.
type Store interface {
	LastRuns(ctx context.Context) ([]LastRun, error)
	LastSuccesses(ctx context.Context) ([]LastSuccess, error)
}

// SQLStore reads the catalog of Bacula from a PostgreSQL database with read-only queries.
type SQLStore struct{ DB *sql.DB }

const lastRunsQuery = `
SELECT DISTINCT ON (j.Name, c.Name)
       j.Name, c.Name, j.Level, j.JobStatus,
       coalesce(j.StartTime, j.SchedTime, now()),
       coalesce(j.JobBytes, 0)::bigint, coalesce(j.JobFiles, 0)::bigint,
       j.JobStatus NOT IN (` + statusTerminal + `)
FROM Job j JOIN Client c ON c.ClientId = j.ClientId
WHERE j.Type = 'B'
ORDER BY j.Name, c.Name, j.JobId DESC`

const lastSuccessesQuery = `
SELECT j.Name, c.Name, max(j.EndTime)
FROM Job j JOIN Client c ON c.ClientId = j.ClientId
WHERE j.Type = 'B' AND j.JobStatus IN (` + statusSuccessList + `) AND j.EndTime IS NOT NULL
GROUP BY j.Name, c.Name`

// LastRuns returns the latest run of every backup job on every client.
func (s SQLStore) LastRuns(ctx context.Context) ([]LastRun, error) {
	rows, err := s.DB.QueryContext(ctx, lastRunsQuery)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []LastRun
	for rows.Next() {
		var r LastRun
		if err := rows.Scan(&r.Job, &r.Client, &r.Level, &r.Status, &r.StartTime, &r.Bytes, &r.Files, &r.Running); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LastSuccesses returns the end of the latest successful run of every backup job on every client.
func (s SQLStore) LastSuccesses(ctx context.Context) ([]LastSuccess, error) {
	rows, err := s.DB.QueryContext(ctx, lastSuccessesQuery)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []LastSuccess
	for rows.Next() {
		var r LastSuccess
		if err := rows.Scan(&r.Job, &r.Client, &r.EndTime); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
