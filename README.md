# YABE — Yet Another Bacula Exporter

> [!WARNING]
> **This project is vibe-coded.** Nearly all of the code, tests, CI and documentation were written by an AI
> coding assistant under human direction. A human reviews and merges the changes, and CI plus a security audit
> back them, but the code has not had the scrutiny of a mature, hand-written project. Read the code before
> trusting it with your backup monitoring, run it with a read-only database role, and expect rough edges.

Prometheus exporter that reports the state of [Bacula](https://www.bacula.org/) backup jobs by reading
the PostgreSQL catalog. It answers two questions without opening Bacula: did the last run of each job
fail, and when was the last successful backup of each client?

Inspired by [funbox/bacula_exporter](https://github.com/funbox/bacula_exporter) (MIT); YABE is a separate
implementation that adds the latest successful run per job and client.

## Metrics

Labels: `job` (Bacula job name) and `client` (Bacula client name). Only backup jobs (`Type = 'B'`) count.

| Metric | Meaning |
|---|---|
| `bacula_up` | 1 if the catalog query succeeded |
| `bacula_job_last_run_info{level,status}` | latest run; `status` is the Bacula `JobStatus` code (`T` OK, `W` OK with warnings, `E`/`e`/`f` error, `A` canceled, `I` incomplete) |
| `bacula_job_last_run_start_timestamp_seconds` | start of the latest run |
| `bacula_job_last_run_bytes`, `bacula_job_last_run_files` | size of the latest run |
| `bacula_job_running` | 1 while the latest run is still running |
| `bacula_job_last_success_timestamp_seconds` | end of the latest run with status `T` or `W` (absent if the job never succeeded) |

Example alerts:

```yaml
- alert: BaculaJobFailed
  expr: bacula_job_last_run_info{status=~"E|e|f|A|I"} == 1
- alert: BaculaBackupStale
  expr: time() - bacula_job_last_success_timestamp_seconds > 26 * 3600
- alert: BaculaExporterDown
  expr: bacula_up == 0
```

A job that has never succeeded has no `bacula_job_last_success_timestamp_seconds`; alert on it with
`bacula_job_last_run_info unless on(job, client) bacula_job_last_success_timestamp_seconds`.

## Usage

The exporter has no TLS or authentication: bind it to a private address (`--web.listen-address`) and restrict who can reach it.
Use `sslmode=verify-full` when the database is not on the same host.

The exporter needs a read-only PostgreSQL user on the Bacula catalog (`SELECT` on `job` and `client`).

```sh
export YABE_DATABASE_URL='postgres://yabe:secret@db.example:5432/bacula?sslmode=disable'
./yabe                       # serves /metrics on :9180
```

| Flag | Default | |
|---|---|---|
| `--web.listen-address` | `:9180` | listen address |
| `--database.url-file` | | file with the connection URL, instead of the environment variable |
| `--database.timeout` | `15s` | timeout of the queries on each scrape |

Container image: `ghcr.io/little-angry-clouds/yabe`. Pin a release (`:X.Y.Z`) in production; `:X.Y` and `:latest`
follow the newest patch and release, and `:main` follows the development branch.

```sh
docker run -p 9180:9180 --env-file yabe.env ghcr.io/little-angry-clouds/yabe:<tag>   # yabe.env: YABE_DATABASE_URL=...
```

## Development

```sh
make lint test build      # golangci-lint, unit tests with the race detector, binary
make integration-test     # needs YABE_TEST_DATABASE_URL pointing to a PostgreSQL server
```

## Releases

Versions follow [semver](https://semver.org). Pushing a tag `vX.Y.Z` runs the full CI, publishes the image as `:X.Y.Z`,
`:X.Y` and `:latest`, and creates the GitHub release with generated notes:

```sh
git tag v0.1.0 && git push origin v0.1.0
```

The weekly `image-refresh` workflow rebuilds `main` and the latest release with fresh base images and a vulnerability scan.

## License

GPL-3.0 (see `LICENSE`).
