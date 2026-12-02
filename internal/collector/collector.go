package collector

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const namespace = "bacula"

// Collector turns the Bacula catalog into Prometheus metrics at scrape time.
type Collector struct {
	store   Store
	timeout time.Duration
	log     *slog.Logger

	up          *prometheus.Desc
	lastRunInfo *prometheus.Desc
	lastRunTime *prometheus.Desc
	lastBytes   *prometheus.Desc
	lastFiles   *prometheus.Desc
	running     *prometheus.Desc
	lastSuccess *prometheus.Desc
}

// New returns a Collector that queries store on every scrape, with the given query timeout.
func New(store Store, timeout time.Duration, log *slog.Logger) *Collector {
	lbl := []string{"job", "client"}
	infoLbl := []string{"job", "client", "level", "status"}
	return &Collector{
		store: store, timeout: timeout, log: log,
		up:          prometheus.NewDesc(namespace+"_up", "1 if the last query to the Bacula catalog succeeded.", nil, nil),
		lastRunInfo: prometheus.NewDesc(namespace+"_job_last_run_info", "Level and status of the latest run of a job (value is always 1). Status is the Bacula JobStatus code: T OK, W OK with warnings, E/e/f error, A canceled, I incomplete.", infoLbl, nil),
		lastRunTime: prometheus.NewDesc(namespace+"_job_last_run_start_timestamp_seconds", "Start time of the latest run of a job, in Unix seconds.", lbl, nil),
		lastBytes:   prometheus.NewDesc(namespace+"_job_last_run_bytes", "Bytes saved by the latest run of a job.", lbl, nil),
		lastFiles:   prometheus.NewDesc(namespace+"_job_last_run_files", "Files saved by the latest run of a job.", lbl, nil),
		running:     prometheus.NewDesc(namespace+"_job_running", "1 if the latest run of a job is still running.", lbl, nil),
		lastSuccess: prometheus.NewDesc(namespace+"_job_last_success_timestamp_seconds", "End time of the latest successful run (status T or W) of a job, in Unix seconds. Absent when the job never succeeded.", lbl, nil),
	}
}

// Describe sends the descriptions of all the metrics of the exporter.
func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{c.up, c.lastRunInfo, c.lastRunTime, c.lastBytes, c.lastFiles, c.running, c.lastSuccess} {
		ch <- d
	}
}

// Collect queries the catalog and sends the metrics; on a query error it only reports bacula_up 0.
func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	runs, err := c.store.LastRuns(ctx)
	if err == nil {
		var successes []LastSuccess
		if successes, err = c.store.LastSuccesses(ctx); err == nil {
			c.emit(ch, runs, successes)
		}
	}
	if err != nil {
		c.log.Error("querying the Bacula catalog", "error", err)
		ch <- prometheus.MustNewConstMetric(c.up, prometheus.GaugeValue, 0)
		return
	}
	ch <- prometheus.MustNewConstMetric(c.up, prometheus.GaugeValue, 1)
}

func (c *Collector) emit(ch chan<- prometheus.Metric, runs []LastRun, successes []LastSuccess) {
	g := prometheus.GaugeValue
	for _, r := range runs {
		ch <- prometheus.MustNewConstMetric(c.lastRunInfo, g, 1, r.Job, r.Client, r.Level, r.Status)
		ch <- prometheus.MustNewConstMetric(c.lastRunTime, g, float64(r.StartTime.Unix()), r.Job, r.Client)
		ch <- prometheus.MustNewConstMetric(c.lastBytes, g, float64(r.Bytes), r.Job, r.Client)
		ch <- prometheus.MustNewConstMetric(c.lastFiles, g, float64(r.Files), r.Job, r.Client)
		running := 0.0
		if r.Running {
			running = 1
		}
		ch <- prometheus.MustNewConstMetric(c.running, g, running, r.Job, r.Client)
	}
	for _, s := range successes {
		ch <- prometheus.MustNewConstMetric(c.lastSuccess, g, float64(s.EndTime.Unix()), s.Job, s.Client)
	}
}
