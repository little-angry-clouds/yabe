// Command yabe is Yet Another Bacula Exporter: it exposes Bacula backup job metrics for Prometheus.
package main

import (
	"database/sql"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/little-angry-clouds/yabe/internal/collector"
)

func main() {
	listen := flag.String("web.listen-address", ":9180", "Address to expose metrics on.")
	dsnFile := flag.String("database.url-file", "", "File with the PostgreSQL connection URL (default: environment variable YABE_DATABASE_URL).")
	timeout := flag.Duration("database.timeout", 15*time.Second, "Timeout of the catalog queries on each scrape.")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	dsn := os.Getenv("YABE_DATABASE_URL")
	if *dsnFile != "" {
		b, err := os.ReadFile(*dsnFile)
		if err != nil {
			log.Error("reading the database URL file", "error", err)
			os.Exit(1)
		}
		dsn = strings.TrimSpace(string(b))
	}
	if dsn == "" {
		log.Error("set YABE_DATABASE_URL or --database.url-file")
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

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("YABE - Yet Another Bacula Exporter: see /metrics\n"))
	})
	log.Info("listening", "address", *listen)
	srv := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Error("serving", "error", err)
		os.Exit(1)
	}
}
