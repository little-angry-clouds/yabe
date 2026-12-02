// Command yabe is Yet Another Bacula Exporter: it exposes Bacula backup job metrics for Prometheus.
package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq" // PostgreSQL driver
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/little-angry-clouds/yabe/internal/collector"
)

const dsnEnv = "YABE_DATABASE_URL"

// loadDSN returns the connection URL from file when given, or from the environment otherwise.
func loadDSN(file string, getenv func(string) string) (string, error) {
	dsn := getenv(dsnEnv)
	if file != "" {
		b, err := os.ReadFile(file) // #nosec G304 -- the path is an operator-supplied flag
		if err != nil {
			return "", fmt.Errorf("reading the database URL file: %w", err)
		}
		dsn = strings.TrimSpace(string(b))
		if dsn == "" {
			return "", errors.New("the database URL file is empty")
		}
	}
	if dsn == "" {
		return "", errors.New("set " + dsnEnv + " or --database.url-file")
	}
	return dsn, nil
}

// newHandler serves /metrics from reg and a short index page.
func newHandler(reg *prometheus.Registry, timeout time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{
		// One scrape at a time: every scrape queries the Bacula catalog.
		MaxRequestsInFlight: 1,
		Timeout:             timeout + 5*time.Second,
	}))
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("YABE - Yet Another Bacula Exporter: see /metrics\n"))
	})
	return mux
}

func main() {
	listen := flag.String("web.listen-address", ":9180", "Address to expose metrics on.")
	dsnFile := flag.String("database.url-file", "", "File with the PostgreSQL connection URL (default: environment variable "+dsnEnv+").")
	timeout := flag.Duration("database.timeout", 15*time.Second, "Timeout of the catalog queries on each scrape.")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	dsn, err := loadDSN(*dsnFile, os.Getenv)
	if err != nil {
		log.Error("configuration", "error", err)
		os.Exit(1)
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Error("opening the database", "error", err)
		os.Exit(1)
	}
	db.SetMaxOpenConns(2)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collector.New(collector.SQLStore{DB: db}, *timeout, log))

	log.Info("listening", "address", *listen)
	srv := &http.Server{Addr: *listen, Handler: newHandler(reg, *timeout), ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout: time.Minute, WriteTimeout: *timeout + 15*time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Error("serving", "error", err)
		os.Exit(1)
	}
}
