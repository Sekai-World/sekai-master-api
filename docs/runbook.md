# Operations Runbook

Personal-project scale: this runbook defines the service objectives, the
minimal alert set, and the recovery paths for sekai-master-api. It replaces
the commercial-grade SLO/dashboards/drill-program requirements from the
roadmap's P3 phase with a leaner equivalent. Alerts live in
[`deploy/observability/prometheus-rules.yaml`](../deploy/observability/prometheus-rules.yaml)
and are applied manually to the monitoring stack.

## SLOs

| Objective | Target | Measured by |
| --- | --- | --- |
| Public read availability | ≥ 99% monthly | `up{job="sekai-master-api"}` / probe failures |
| Public read latency | p95 < 1s | `sekai_http_server_request_duration_ms` histogram |
| Master-data freshness | every configured region has a successful sync within 48h | `sekai_master_data_region_last_synced_unix{region}` |

Error budget is tracked informally: if an objective is breached in a month,
investigate and fix before adding features; no formal budget accounting.

## Alerts → runbook sections

| Alert | Meaning | Runbook |
| --- | --- | --- |
| `SekaiMasterDataRegionStale` | a region has not synced successfully in 48h | [Master data freshness](#master-data-freshness) |
| `SekaiMasterDataSyncFailed` | sync status is `failed` for a region, including failed PostgreSQL writes | [Sync failed or stuck](#sync-failed-or-stuck) |
| `SekaiMasterDataSyncStuck` | sync running > 6h | [Sync failed or stuck](#sync-failed-or-stuck) |
| `SekaiPublicReadDown` | scrape target down 5m | [Public read endpoint down](#public-read-endpoint-down) |
| `SekaiPublicReadLatencyHigh` | p95 latency > 1s for 15m | [Public read endpoint down](#public-read-endpoint-down) |
| `SekaiMasterDataRegionEmpty` | PostgreSQL holds no master data records for a region | [PostgreSQL restore](#postgresql-restore) |

## Recovery paths

Each path lists the exact command(s), the verification step, and the target
objectives. RTO/RPO targets are intentionally modest for a personal service.

### Master data freshness

A region exceeding the 48h freshness target usually means the upstream
repository has no new commits (benign) or the sync is failing. The control
(or standalone) pod polls upstream every `MASTER_DATA_POLL_INTERVAL_SECONDS` (default 1800) and
syncs a region whose commit changed or whose latest sync did not succeed, so a
stale region with new upstream commits points at polling being disabled
(`0`, or `MASTER_DATA_AUTO_SYNC=false`) or at failing syncs.

1. Check current status: open the admin dashboard (`/admin`) and look at
   per-region sync status, or `GET /api/v1/master-data/status`.
2. Check upstream: does the source repository have recent commits? If not,
   no action is needed — the alert will clear after the next sync or can be
   silenced.
3. Trigger a sync: `POST /api/v1/admin/master-data/sync` (admin bearer token
   required), or restart the control pod to trigger the startup sync.
4. Verify: status turns `success` and the region's `last_synced` timestamp is
   current.
5. To check what a record holds on the PostgreSQL store, run
   `sekai-master-api dump --region <region> --entity <entity> --key <id>` with
   the pod's `DATABASE_URL`; see
   [Inspecting records](postgres-master-data-store.md#inspecting-records).

### Sync failed or stuck

1. Inspect logs: `kubectl logs -l app.kubernetes.io/component=control -c serve` —
   or the compose/Grafana equivalent — and look for sync error messages.
2. Common causes: upstream GitHub API failures, PostgreSQL connectivity, or
   (since #80) the sync lease being held by another pod
   (`ErrSyncLeaseHeld`, webhook responds 409 with `Retry-After`).
3. If a lease is stuck beyond its TTL (default 60s with 20s heartbeats), the
   next acquire takes over automatically; only intervene if the takeover
   itself fails.
4. Verify: region status returns to `success`/`pending` and
   `sekai_master_data_sync_running` returns to 0 after the run.

### Public read endpoint down

1. Check pod state: `kubectl get pods -l app.kubernetes.io/name=sekai-master-api`.
2. Check readiness: `kubectl describe pod <pod>` — `/readyz` fails when
   PostgreSQL is unreachable or a region has no persisted records.
3. Fix the dependency first (see PostgreSQL restore), then the pods recover
   on their own.
4. Rollback if a recent rollout broke it (see Rollback).
5. Verify: `scripts/smoke.sh <public-url>` passes.

### Cache flush

Master data lives in PostgreSQL (see
[the store design](postgres-master-data-store.md)); Redis holds no master data
and is not a readiness input. Flushing or losing Redis needs no action.

### Edge cache looks stale

With `EDGE_CACHE_PURGE_ENABLED=true`, public answers stay at the Cloudflare
edge for up to a day (live) or a week (catalogue) and are purged by tag after
each sync that writes new data ([api.md](api.md#purging)). If the site shows
old data after a successful sync:

1. Check the purge: `sekai_edge_cache_purge_attempts_total{outcome="failed"}`
   and the control pod's `edge cache purge failed` and `edge cache purge
   requeued` log lines (a `403` means the API token lacks the zone's Cache
   Purge permission; failed background purges are retried every 5 minutes).
   Confirm the flag is set on the control pod as well as the serve pods. If a
   rollout changed response bodies, check that `master-data` was purged after
   the serve pods rolled ([release.md](release.md#edge-cache-purge)).
   A purge that can never succeed keeps requeueing every 5 minutes, so alert
   on `increase(sekai_edge_cache_purge_attempts_total{outcome="failed"}[30m]) > 0`
   (not yet in `prometheus-rules.yaml`; add it when purging is enabled).
2. Purge by hand (admin bearer token required):

   ```sh
   curl -X POST https://master-api-admin.example.com/api/v1/admin/master-data/edge-cache/purge \
     -H "Authorization: Bearer $ADMIN_TOKEN" -H "Content-Type: application/json" \
     -d '{"regions":["jp"]}'
   ```

   Leave out the body to purge `master-data`, every answer of this API; do
   that after a rollout that changes response bodies without a sync.
3. Verify: the answer lists the purged tags, and a public `GET` of the region
   shows the new data (the first request after a purge is a cache miss).

### PostgreSQL restore

- Recovery objective: **RPO ≤ 24h, RTO ≤ 1h** (a daily dump is sufficient for
  a personal deployment).
- Backup (run daily, e.g. a CronJob):
  `pg_dump "$DATABASE_URL" -Fc -f /backup/sekai-master-api-$(date +%F).dump`
- Restore:
  1. Stop the control role (it owns migrations and sync):
     `kubectl scale deploy/sekai-master-api-control --replicas=0`.
  2. `pg_restore --clean --if-exists -d "$DATABASE_URL" <dump-file>`.
  3. Restart control: `kubectl scale deploy/sekai-master-api-control --replicas=1`.
- Verify: `GET /api/v1/master-data/status` returns the pre-incident region
  statuses; serve pods turn ready; `scripts/smoke.sh` passes.
- Master data alone does not need a restore: the source repositories on GitHub
  are its canonical copy, so a forced full sync
  (`POST /api/v1/admin/master-data/sync/force`) rewrites every region.
  Use it when `SekaiMasterDataRegionEmpty` fires but the database is healthy.

### Rollback

- Recovery objective: **RTO ≤ 15min**.
- Command: `helm rollback <release> <previous-revision>` — or redeploy the
  previous image digest, which is recorded in each release's notes and step
  summary (see `docs/release.md`).
- Verify: `scripts/smoke.sh <public-url>` passes and the admin dashboard
  reports the expected version.
- Images from before the Redis store was removed default to
  `MASTER_DATA_STORE=redis`. When rolling back to one that already has the
  PostgreSQL store, set `MASTER_DATA_STORE=postgres`, or it serves whatever
  Redis still holds.

## Drill cadence

- Run a PostgreSQL restore drill (dump → restore into a scratch database)
  after major data-plane changes and at least quarterly; record the measured
  RTO in this file or the release notes.
- Exercise a rollback whenever the release pipeline changes.
