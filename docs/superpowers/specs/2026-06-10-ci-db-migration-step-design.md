# CI Database-Migration Step (staging + prod)

**Date:** 2026-06-10
**Status:** Approved design — pending implementation plan
**Branch:** `feat/ci-db-migration`

## Problem

On 2026-06-10 production returned "Failed to create meal" for every meal
submission. Root cause, confirmed from the prod Lambda log
(`/aws/lambda/nutrits-prod-bedrock-processor`):

```
ERROR "Failed to insert pending meal"
error: failed to insert pending meal with image:
       pq: column "image_s3_key" of relation "meals" does not exist
```

The meal-image feature shipped as two coupled changes:

- **Code** (`56e5981`): `AnalyzeMeal` now inserts into the `image_s3_key`
  column (`server/internal/db/meals.go` `InsertPendingWithImage`).
- **Schema** (`server/migrations/0004_add_meal_image.sql`):
  `ALTER TABLE meals ADD COLUMN image_s3_key TEXT;`

CI auto-deploys code on merge to `main`/`staging`, but **migrations are a
manual step** run via `cmd/migrate` through the bastion tunnel — there is no
`migrate` step in `.build.yml` or the deploy scripts. The manual step was
missed for this release, so deployed code referenced a column the prod
database did not have.

## Goal

Make schema migrations a deterministic part of the deploy pipeline so code can
never again be deployed against a database that has not had its pending
migrations applied. The migration must run **before** code that depends on it,
and a migration failure must **abort the deploy**.

Non-goals: applying the outstanding `0004` migration to prod (handled
out-of-band; the first pipeline run on `main` will apply it). No change to how
migrations are authored or to the `cmd/migrate` tool's logic.

## Constraints / context

- Aurora Postgres lives in **private subnets**. The only existing automated
  path into the VPC from CI is `ssm:SendCommand` against the **bastion host**,
  which the CI IAM user (`nutrits-ci-deploy`) already holds, and which the
  bastion is already permitted to reach Aurora over (SG rule
  `aurora_from_host`).
- CI is sourcehut (`.build.yml`), image `alpine/edge`, with `aws-cli`, `go`,
  `zip`, `nodejs`, `npm`. It authenticates as the `nutrits-ci-deploy` IAM user.
- The CI user already has: S3 `PutObject`/`GetObject`/`ListBucket` on
  `nutrits-artifacts`; `ssm:SendCommand` to `AWS-RunShellScript` on the bastion
  instance ARN; `ssm:GetCommandInvocation` on `*`; `ssm:GetParameter` on
  `/shared/*`. **No new CI IAM permission is required.**
- The DB-admin Secrets Manager secret `nutrits-shared-db-password-<suffix>`
  already contains JSON with `host`, `port`, `username`, `password` (see
  `infra` `tf/shared/aurora.tf`). The bastion needs only this one secret to run
  a migration. Database name is `nutritsdb`.
- The bastion instance id is published at the existing `/shared/...` SSM
  parameter (`host_instance_id`), readable by CI.
- Per-environment schema (the `DB_SCHEMA` the running Lambda uses, set in
  `infra` `tf/nutrits/{prod,staging}`): **prod → `production`**, **staging →
  `staging`**. The migrate step applies migrations to the schema matching the
  deploy environment.
- `cmd/migrate` is idempotent: it records applied migrations in a tracking
  table and applies only pending ones, so re-running on every deploy is safe.
- The `server/migrations/` directory sits one level above `cmd/migrate`, so Go
  `embed.FS` cannot reach it without restructuring. The SQL files are therefore
  shipped alongside the binary rather than embedded.

## Approach (chosen: A — SSM SendCommand to bastion)

Two alternatives were considered and rejected:

- **B — SSM port-forward tunnel, run `migrate` in CI:** requires a new
  `ssm:StartSession` grant *and* delivering DB-admin credentials onto sr.ht.
  Rejected: more new IAM and puts prod DB credentials on the CI provider.
- **C — dedicated migration Lambda in the VPC:** requires a new
  `lambda:InvokeFunction` grant and a new function to provision and maintain.
  Rejected: more infra surface for no benefit over A.

**A** reuses the existing SendCommand grant, runs migrations from inside the
VPC, and keeps DB-admin credentials off sr.ht entirely (read only by the
bastion from Secrets Manager).

### Pipeline placement and failure semantics

A new `migrate` task in `.build.yml` runs **before** `deploy-server` and
`deploy-nutrition-mcp`, gated on the same `~/.build-server` flag (i.e. it runs
on **every server deploy**, not only when `server/migrations/` changed — this
closes the gap where a migration and the code using it land in separate
commits). The environment (`production` vs `staging` schema) is derived from
the existing `~/.deploy-env` file. If the migration step fails, the build
aborts and no new code is deployed.

### Execution flow

1. **Build + bundle (CI):** build the `migrate` tool for `linux/amd64`
   (`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o migrate ./cmd/migrate`),
   zip it together with `server/migrations/*.sql`, upload to
   `s3://nutrits-artifacts/migrate/<git-sha>/migrate.zip` (CI already has
   `PutObject`).
2. **Dispatch (CI):** read the bastion instance id from the `/shared/...` SSM
   parameter, then `aws ssm send-command` (document `AWS-RunShellScript`)
   instructing the bastion to:
   - `aws s3 cp` the bundle and `unzip` it to a temp dir,
   - read the `nutrits-shared-db-password` secret and parse `host`/`port`/
     `username`/`password` with `jq`,
   - run `./migrate -dir migrations` with `DB_HOST`/`DB_PORT`/`DB_USER`/
     `DB_PASSWORD` from the secret, `DB_NAME=nutritsdb`, `DB_SCHEMA=<env>`,
     `DB_SSLMODE=require`.
3. **Poll + surface (CI):** poll `ssm:GetCommandInvocation` until the
   invocation reaches a terminal state, echo the bastion's `StandardOutput`/
   `StandardErrorContent` into the build log, and exit non-zero (failing the
   build) unless the status is `Success`.

### New / changed artifacts

**`nutrits` repo:**
- `scripts/deploy-migrate.sh <staging|prod>` — build → zip → upload →
  SendCommand → poll. Mirrors the style of the existing `scripts/deploy-*.sh`
  and `infra/scripts/setup-host-for-slowmonster` (which already uses
  `aws ssm send-command --document-name AWS-RunShellScript`).
- `.build.yml` — new `migrate` task wired in before `deploy-server`, gated on
  `~/.build-server`, passing `$(cat ~/.deploy-env)`.

**`infra` repo (`tf/shared/host.tf`):**
- Add one statement to the bastion `host_secrets` IAM policy:
  `secretsmanager:GetSecretValue` on the `aws_secretsmanager_secret.db_password`
  ARN. (The policy currently covers only the Tailscale/Loki secrets.)
- Ensure the bastion has `aws-cli`, `jq`, and `unzip` available; add to the
  instance `user_data` package install if not already present.

## Schema → environment mapping

| Deploy branch | `~/.deploy-env` | `DB_SCHEMA` passed to migrate |
| ------------- | --------------- | ----------------------------- |
| `main`        | `prod`          | `production`                  |
| `staging`     | `staging`       | `staging`                     |

`deploy-migrate.sh` maps the deploy-env token to the schema name explicitly
(prod → `production`), keeping the mapping in one place.

## Error handling

- **Migration SQL fails / DB unreachable:** the bastion `migrate` exits
  non-zero; the SendCommand invocation status is `Failed`; CI surfaces the
  bastion output and fails the build before any deploy task runs.
- **SendCommand cannot reach the bastion / IAM gap:** `send-command` or the
  invocation errors; CI fails the build.
- **Secret read fails on the bastion** (e.g. IAM grant not yet applied): the
  bastion script exits non-zero with the AWS error in `StandardErrorContent`;
  CI fails the build. This is the expected signal if the infra grant is missing.
- **No pending migrations:** `migrate` is a no-op and exits zero; deploy
  proceeds normally.

## Testing

- **Shell-level:** `deploy-migrate.sh` validates its env argument and the
  deploy-env→schema mapping; lint with `shellcheck` where available.
- **Staging end-to-end (primary validation):** trigger a `staging` deploy and
  confirm (a) the SendCommand runs on the bastion and applies pending
  migrations to the `staging` schema, (b) a deliberately failing migration
  causes the invocation to report `Failed` and aborts the build **before**
  `deploy-server`, and (c) a deploy with no pending migrations is a clean
  no-op.
- The outstanding `0004` prod gap is **not** addressed here; the first
  `main` pipeline run after this ships applies it automatically.

## Rollout note

This change touches `server/`-adjacent CI only via `.build.yml` and
`scripts/`. Because the `migrate` task is gated on `~/.build-server`, and
merging this work also changes files under the server build's detection, the
first `main` deploy after merge will run the migrate step and apply the pending
`0004` migration to the `production` schema — self-healing the live outage.
The `infra` bastion-secret grant must be applied **before** that first run, or
the migrate step will fail on the secret read (failing safe: no code deploys).
