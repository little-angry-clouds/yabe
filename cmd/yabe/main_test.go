package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadDSN(t *testing.T) {
	file := filepath.Join(t.TempDir(), "url")
	if err := os.WriteFile(file, []byte("postgres://from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(empty, []byte(" \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, file string
		env        map[string]string
		want       string
		wantErr    bool
	}{
		{"environment", "", map[string]string{dsnEnv: "postgres://from-env"}, "postgres://from-env", false},
		{"file wins and is trimmed", file, map[string]string{dsnEnv: "postgres://from-env"}, "postgres://from-file", false},
		{"empty file", empty, map[string]string{dsnEnv: "postgres://from-env"}, "", true},
		{"nothing set", "", nil, "", true},
		{"missing file", filepath.Join(t.TempDir(), "absent"), nil, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := loadDSN(c.file, env(c.env))
			if (err != nil) != c.wantErr || got != c.want {
				t.Fatalf("got (%q, %v), want (%q, error=%v)", got, err, c.want, c.wantErr)
			}
		})
	}
}

func TestHandler(t *testing.T) {
	reg := prometheus.NewRegistry()
	reg.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "bacula_up"}, func() float64 { return 1 }))
	h := newHandler(reg, time.Second)

	for path, want := range map[string]struct {
		code int
		body string
	}{
		"/metrics": {http.StatusOK, "bacula_up 1"},
		"/":        {http.StatusOK, "Yet Another Bacula Exporter"},
		"/nope":    {http.StatusNotFound, ""},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
		if rec.Code != want.code || !strings.Contains(rec.Body.String(), want.body) {
			t.Errorf("%s: got %d %q, want %d containing %q", path, rec.Code, rec.Body.String(), want.code, want.body)
		}
	}
}
