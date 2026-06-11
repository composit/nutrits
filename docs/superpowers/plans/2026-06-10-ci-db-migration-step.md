# CI Database-Migration Step Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `migrate` step to the sourcehut pipeline so pending schema migrations are applied (staging + prod) before any code that depends on them is deployed — preventing the "Failed to create meal" class of outage caused by a missing `image_s3_key` column.

**Architecture:** On every server deploy, CI builds the `cmd/migrate` tool for linux/amd64, bundles it with `server/migrations/*.sql` into a `.tar.gz`, uploads it to the `nutrits-artifacts` S3 bucket, then issues `ssm:SendCommand` (`AWS-RunShellScript`) to the bastion. The bastion — which is inside the VPC and can reach Aurora — downloads the bundle, reads the DB-admin secret, and runs `migrate` against the environment's schema (`production` or `staging`). CI polls the invocation and fails the build (before deploying code) if the migration does not succeed.

**Tech Stack:** Bash, sourcehut CI (`.build.yml`), AWS CLI (SSM SendCommand / Secrets Manager / S3), Go (`cmd/migrate`, unchanged), Terraform (infra repo bastion IAM).

**Repos touched:**
- `nutrits` (this worktree, `trees/ci-db-migration`): `scripts/deploy-migrate.sh`, `.build.yml`.
- `infra` (`~/repos/infra/trees/main`): `tf/shared/host.tf` — bastion IAM grants + a new SSM parameter. Applied via the `botpile` AWS profile per the repo's "apply-from-this-env" workflow (no `pass` available here), then committed.

**Concrete environment values (already resolved):**
- Region: `us-east-1`
- Artifacts bucket: `nutrits-artifacts` (`arn:aws:s3:::nutrits-artifacts`)
- Bastion instance id (SSM `/shared/bastion-instance-id`): `<BASTION_INSTANCE_ID>`
- Bastion IAM role: `nutrits-shared-bastion-role`
- DB-admin secret: `<DB_ADMIN_SECRET_ID>` (JSON keys: `host`, `port`, `username`, `password`)
- DB name: `nutritsdb`
- Schema mapping: deploy-env `prod` → schema `production`; `staging` → schema `staging`

---

## File Structure

| File | Repo | Responsibility |
| ---- | ---- | -------------- |
| `scripts/deploy-migrate.sh` | nutrits | Build+bundle migrate tool, upload to S3, SendCommand to bastion, poll, surface output, set exit code. Pure helpers (`schema_for_env`, arg validation) are sourceable for unit testing. |
| `scripts/deploy-migrate_test.sh` | nutrits | Bash unit tests for `schema_for_env` and argument validation (no AWS calls). |
| `.build.yml` | nutrits | New `migrate` task, gated on `~/.build-server`, ordered before `deploy-server`. |
| `tf/shared/host.tf` | infra | New inline role policy `nutrits-shared-bastion-migrate` (read DB secret + read artifacts bucket) and SSM parameter `/shared/db-secret-id`. |

---

## Task 1: `deploy-migrate.sh` with testable schema mapping

**Files:**
- Create: `scripts/deploy-migrate.sh`
- Test: `scripts/deploy-migrate_test.sh`

- [ ] **Step 1: Write the failing test**

Create `scripts/deploy-migrate_test.sh`:

```bash
#!/usr/bin/env bash
# Unit tests for deploy-migrate.sh pure helpers (no AWS calls).
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
# Sourcing must NOT run main (guarded by BASH_SOURCE check in the script).
# shellcheck disable=SC1091
source "$HERE/deploy-migrate.sh"

fail=0
assert_eq() { # $1=actual $2=expected $3=label
  if [ "$1" != "$2" ]; then
    echo "FAIL: $3: expected '$2', got '$1'"; fail=1
  else
    echo "ok: $3"
  fi
}
assert_rc() { # $1=actual_rc $2=expected_rc $3=label
  if [ "$1" != "$2" ]; then
    echo "FAIL: $3: expected rc $2, got $1"; fail=1
  else
    echo "ok: $3"
  fi
}

assert_eq "$(schema_for_env prod)"    "production" "prod maps to production schema"
assert_eq "$(schema_for_env staging)" "staging"    "staging maps to staging schema"

schema_for_env bogus >/dev/null 2>&1; assert_rc "$?" "1" "unknown env returns rc 1"
validate_env "" >/dev/null 2>&1;       assert_rc "$?" "1" "empty env rejected"
validate_env "prod" >/dev/null 2>&1;   assert_rc "$?" "0" "prod env accepted"
validate_env "staging" >/dev/null 2>&1; assert_rc "$?" "0" "staging env accepted"

[ "$fail" = 0 ] && echo "ALL PASS" || { echo "TESTS FAILED"; exit 1; }
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bash scripts/deploy-migrate_test.sh`
Expected: FAIL — `deploy-migrate.sh` does not exist yet (source error / `schema_for_env: command not found`).

- [ ] **Step 3: Write `scripts/deploy-migrate.sh`**

Create `scripts/deploy-migrate.sh`:

```bash
#!/usr/bin/env bash
# Build the migrate tool, bundle it with the SQL migrations, upload to S3,
# and run it against the environment's Aurora schema via SSM on the bastion.
#
# Usage: scripts/deploy-migrate.sh <staging|prod>
#
# Reuses the nutrits-ci-deploy IAM grants (S3 PutObject on nutrits-artifacts,
# ssm:SendCommand to the bastion, ssm:GetCommandInvocation, ssm:GetParameter
# on /shared/*). The bastion reads the DB-admin secret and reaches Aurora.
set -euo pipefail

PROJECT="${PROJECT:-nutrits}"
ARTIFACT_BUCKET="${ARTIFACT_BUCKET:-nutrits-artifacts}"
AWS_REGION="${AWS_DEFAULT_REGION:-us-east-1}"
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"

# --- pure helpers (sourceable, no side effects) ---

# validate_env <token>: 0 if staging|prod, else 1 with a message on stderr.
validate_env() {
  case "${1:-}" in
    staging|prod) return 0 ;;
    *) echo "Usage: deploy-migrate.sh <staging|prod>" >&2; return 1 ;;
  esac
}

# schema_for_env <token>: prints the DB schema name, or rc 1 for unknown env.
schema_for_env() {
  case "${1:-}" in
    prod)    echo "production" ;;
    staging) echo "staging" ;;
    *) echo "schema_for_env: unknown env '${1:-}'" >&2; return 1 ;;
  esac
}

# --- main (runs only when executed, not when sourced) ---

main() {
  local env="${1:-}"
  validate_env "$env" || exit 1
  local schema
  schema="$(schema_for_env "$env")"

  local version
  version="$(git -C "$REPO_ROOT" rev-parse --short HEAD)"
  local build_dir="$REPO_ROOT/build/migrate"
  rm -rf "$build_dir"
  mkdir -p "$build_dir"

  echo "Building migrate tool (linux/amd64)..."
  ( cd "$REPO_ROOT/server" &&
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$build_dir/migrate" ./cmd/migrate )

  echo "Bundling migrations..."
  cp -r "$REPO_ROOT/server/migrations" "$build_dir/migrations"
  ( cd "$build_dir" && tar czf migrate.tgz migrate migrations )

  local s3_key="migrate/$version/migrate.tgz"
  echo "Uploading s3://$ARTIFACT_BUCKET/$s3_key ..."
  aws s3 cp "$build_dir/migrate.tgz" "s3://$ARTIFACT_BUCKET/$s3_key" \
    --region "$AWS_REGION" --quiet

  echo "Resolving bastion instance id and DB secret id..."
  local instance_id secret_id
  instance_id="$(aws ssm get-parameter --region "$AWS_REGION" \
    --name /shared/bastion-instance-id --query 'Parameter.Value' --output text)"
  secret_id="$(aws ssm get-parameter --region "$AWS_REGION" \
    --name /shared/db-secret-id --query 'Parameter.Value' --output text)"

  # Remote script executed on the bastion. Placeholders are substituted below.
  local remote
  remote="$(cat <<'REMOTE'
set -euo pipefail
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
cd "$WORK"
aws s3 cp "s3://__BUCKET__/__S3_KEY__" migrate.tgz --region __REGION__
tar xzf migrate.tgz
CONFIG="$(aws secretsmanager get-secret-value --secret-id __SECRET_ID__ \
  --query SecretString --output text --region __REGION__)"
export DB_HOST="$(echo "$CONFIG" | jq -r '.host')"
export DB_PORT="$(echo "$CONFIG" | jq -r '.port')"
export DB_USER="$(echo "$CONFIG" | jq -r '.username')"
export DB_PASSWORD="$(echo "$CONFIG" | jq -r '.password')"
export DB_NAME="nutritsdb"
export DB_SCHEMA="__SCHEMA__"
export DB_SSLMODE="require"
chmod +x ./migrate
echo "Applying migrations to schema __SCHEMA__ ..."
./migrate -dir migrations
REMOTE
)"
  remote="${remote//__BUCKET__/$ARTIFACT_BUCKET}"
  remote="${remote//__S3_KEY__/$s3_key}"
  remote="${remote//__REGION__/$AWS_REGION}"
  remote="${remote//__SECRET_ID__/$secret_id}"
  remote="${remote//__SCHEMA__/$schema}"

  local params
  params="$(jq -n --arg s "$remote" '{commands: [$s]}')"

  echo "Dispatching migration to bastion ($instance_id), schema=$schema ..."
  local cmd_id
  cmd_id="$(aws ssm send-command --region "$AWS_REGION" \
    --instance-ids "$instance_id" \
    --document-name "AWS-RunShellScript" \
    --timeout-seconds 300 \
    --comment "nutrits migrate ($env/$schema $version)" \
    --parameters "$params" \
    --query 'Command.CommandId' --output text)"
  echo "SSM command: $cmd_id"

  local status=""
  local i
  for i in $(seq 1 75); do
    status="$(aws ssm get-command-invocation --region "$AWS_REGION" \
      --command-id "$cmd_id" --instance-id "$instance_id" \
      --query 'Status' --output text 2>&1 || true)"
    case "$status" in
      Success)
        echo "Migration succeeded. Output:"
        aws ssm get-command-invocation --region "$AWS_REGION" \
          --command-id "$cmd_id" --instance-id "$instance_id" \
          --query 'StandardOutputContent' --output text
        exit 0
        ;;
      Failed|TimedOut|Cancelled)
        echo "Migration FAILED ($status). Output:" >&2
        aws ssm get-command-invocation --region "$AWS_REGION" \
          --command-id "$cmd_id" --instance-id "$instance_id" \
          --query 'StandardOutputContent' --output text >&2 || true
        aws ssm get-command-invocation --region "$AWS_REGION" \
          --command-id "$cmd_id" --instance-id "$instance_id" \
          --query 'StandardErrorContent' --output text >&2 || true
        exit 1
        ;;
      InProgress|Pending|"") ;;
      *) echo "Unexpected status: $status" >&2 ;;
    esac
    sleep 4
  done
  echo "Error: timed out waiting for migration (last status: $status)" >&2
  exit 1
}

# Run main only when executed directly, so tests can source the helpers.
if [ "${BASH_SOURCE[0]}" = "${0}" ]; then
  main "$@"
fi
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `bash scripts/deploy-migrate_test.sh`
Expected: every line `ok:` then `ALL PASS`.

- [ ] **Step 5: Lint**

Run: `nix-shell -p shellcheck --run 'shellcheck scripts/deploy-migrate.sh scripts/deploy-migrate_test.sh'`
Expected: no warnings. (The `source` in the test is annotated with `# shellcheck disable=SC1091`.)

- [ ] **Step 6: Make scripts executable and commit**

```bash
chmod +x scripts/deploy-migrate.sh scripts/deploy-migrate_test.sh
git add scripts/deploy-migrate.sh scripts/deploy-migrate_test.sh
git commit -m "feat(ci): add deploy-migrate.sh to run migrations on the bastion via SSM"
```

---

## Task 2: Wire the `migrate` task into `.build.yml`

**Files:**
- Modify: `.build.yml` (add a `migrate` task between `detect-changes` and `deploy-server`)

- [ ] **Step 1: Add the `migrate` task**

In `.build.yml`, under `tasks:`, insert this task **immediately before** the `deploy-server` task (so a migration failure aborts the build before any code is deployed):

```yaml
  - migrate: |
      [ -f ~/.build-server ] || exit 0
      cd nutrits
      ./scripts/deploy-migrate.sh "$(cat ~/.deploy-env)"
```

The resulting task order must be: `determine-env`, `detect-changes`, `migrate`, `deploy-server`, `deploy-nutrition-mcp`, `deploy-ui`.

- [ ] **Step 2: Verify the YAML parses and ordering is correct**

Run:
```bash
nix-shell -p yq-go --run 'yq -e ".tasks | map(keys[0])" .build.yml'
```
Expected output (a YAML/JSON list) containing, in order:
`determine-env, detect-changes, migrate, deploy-server, deploy-nutrition-mcp, deploy-ui`.

- [ ] **Step 3: Commit**

```bash
git add .build.yml
git commit -m "feat(ci): run DB migrations before deploying server code"
```

---

## Task 3: Infra — grant the bastion DB-secret + artifacts read, and publish the secret id

This task is in the **infra repo** (`~/repos/infra/trees/main`). Per that repo's "apply-from-this-env" workflow, edit the Terraform, apply the equivalent change with the `botpile` AWS profile (no `pass` is available in this environment to run a full `terraform apply` of `tf/shared`), then commit the matching Terraform. Inline role policies and `put-parameter --overwrite` are idempotent upserts, so a later real `terraform apply` reconciles cleanly.

**Files:**
- Modify: `tf/shared/host.tf` (add one `aws_iam_role_policy` and one `aws_ssm_parameter`)

- [ ] **Step 1: Add the Terraform**

In `tf/shared/host.tf`, after the existing `aws_iam_role_policy "host_secrets"` block, add:

```hcl
# Allow the bastion to run DB migrations dispatched by CI:
#   - read the DB-admin secret (host/port/username/password)
#   - download the migrate bundle from the artifacts bucket
resource "aws_iam_role_policy" "host_migrate" {
  name = "${var.project_name}-shared-bastion-migrate"
  role = aws_iam_role.host_role.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid      = "ReadDBSecret"
        Effect   = "Allow"
        Action   = ["secretsmanager:GetSecretValue"]
        Resource = [aws_secretsmanager_secret.db_password.arn]
      },
      {
        Sid      = "ReadMigrateBundle"
        Effect   = "Allow"
        Action   = ["s3:GetObject"]
        Resource = ["${aws_s3_bucket.artifacts.arn}/migrate/*"]
      }
    ]
  })
}

# Publish the DB-admin secret id so CI (which cannot list secrets) can tell the
# bastion which secret to read. Mirrors /shared/bastion-instance-id.
resource "aws_ssm_parameter" "db_secret_id" {
  name  = "/shared/db-secret-id"
  type  = "String"
  value = aws_secretsmanager_secret.db_password.id
}
```

- [ ] **Step 2: Format and validate the Terraform**

Run:
```bash
cd ~/repos/infra/trees/main
nix-shell -p terraform --run 'terraform -chdir=tf/shared fmt && terraform -chdir=tf/shared validate' 2>&1 | tail -5
```
Expected: `fmt` makes no further changes to the new block; `validate` reports `Success! The configuration is valid.` (If `validate` requires `init`, run `terraform -chdir=tf/shared init -backend=false` first.)

- [ ] **Step 3: Apply the IAM policy via the botpile profile**

```bash
aws --profile botpile --region us-east-1 iam put-role-policy \
  --role-name nutrits-shared-bastion-role \
  --policy-name nutrits-shared-bastion-migrate \
  --policy-document '{
    "Version":"2012-10-17",
    "Statement":[
      {"Sid":"ReadDBSecret","Effect":"Allow","Action":["secretsmanager:GetSecretValue"],
       "Resource":["arn:aws:secretsmanager:us-east-1:<AWS_ACCOUNT_ID>:secret:<DB_ADMIN_SECRET_ID>*"]},
      {"Sid":"ReadMigrateBundle","Effect":"Allow","Action":["s3:GetObject"],
       "Resource":["arn:aws:s3:::nutrits-artifacts/migrate/*"]}
    ]
  }'
```
Note: the Secrets Manager ARN has a random 6-char suffix; the trailing `*` matches it. Confirm the exact ARN first with:
`aws --profile botpile --region us-east-1 secretsmanager describe-secret --secret-id <DB_ADMIN_SECRET_ID> --query ARN --output text`
and substitute it into the `Resource` above (keeping a trailing `*` is also fine).

Expected: no output (success).

- [ ] **Step 4: Publish the secret id to SSM via botpile**

```bash
aws --profile botpile --region us-east-1 ssm put-parameter \
  --name /shared/db-secret-id --type String \
  --value <DB_ADMIN_SECRET_ID> --overwrite
```
Expected: a JSON response with a `Version` number.

- [ ] **Step 5: Verify the bastion can now read the secret and the bucket prefix**

Run (sends a probe command to the bastion and waits):
```bash
R=us-east-1; I=<BASTION_INSTANCE_ID>
cid=$(aws --profile botpile --region $R ssm send-command --instance-ids $I \
  --document-name AWS-RunShellScript \
  --parameters 'commands=["aws secretsmanager get-secret-value --secret-id <DB_ADMIN_SECRET_ID> --query SecretString --output text --region us-east-1 | jq -r .host"]' \
  --query 'Command.CommandId' --output text)
for i in $(seq 1 20); do s=$(aws --profile botpile --region $R ssm get-command-invocation --command-id "$cid" --instance-id $I --query 'Status' --output text 2>/dev/null); case "$s" in Success|Failed) break;; esac; sleep 3; done
echo "status=$s"
aws --profile botpile --region $R ssm get-command-invocation --command-id "$cid" --instance-id $I --query 'StandardOutputContent' --output text
```
Expected: `status=Success` and the Aurora cluster endpoint hostname printed (proves secret read + jq work on the bastion).

- [ ] **Step 6: Commit the Terraform (infra repo)**

```bash
cd ~/repos/infra/trees/main
git add tf/shared/host.tf
git commit -m "feat(bastion): allow DB-secret + migrate-bundle read; publish /shared/db-secret-id

Lets CI dispatch nutrits DB migrations to the bastion via SSM SendCommand.
Applied out-of-band with the botpile profile; this commit records the
matching Terraform (idempotent inline policy + SSM parameter)."
```

---

## Task 4: Staging end-to-end validation

This validates the whole path against the **staging** schema before merging. It requires AWS credentials with the CI grants; use the `botpile` profile (admin) from this environment.

**Files:** none (validation only)

- [ ] **Step 1: Run the migrate script against staging**

```bash
cd ~/repos/nutrits/trees/ci-db-migration
AWS_PROFILE=botpile AWS_DEFAULT_REGION=us-east-1 bash scripts/deploy-migrate.sh staging
```
Expected: builds the tool, uploads the bundle, dispatches to the bastion, prints `Migration succeeded.` and the migrate tool's output (applying any pending migrations, or "no pending migrations"), exit code 0.

- [ ] **Step 2: Confirm the staging schema now has the column**

```bash
R=us-east-1; I=<BASTION_INSTANCE_ID>
cid=$(aws --profile botpile --region $R ssm send-command --instance-ids $I \
  --document-name AWS-RunShellScript \
  --parameters 'commands=["CFG=$(aws secretsmanager get-secret-value --secret-id <DB_ADMIN_SECRET_ID> --query SecretString --output text --region us-east-1); PGPASSWORD=$(echo \"$CFG\" | jq -r .password) psql -h $(echo \"$CFG\" | jq -r .host) -U $(echo \"$CFG\" | jq -r .username) -d nutritsdb -At -c \"SELECT 1 FROM information_schema.columns WHERE table_schema=''staging'' AND table_name=''meals'' AND column_name=''image_s3_key''\""]' \
  --query 'Command.CommandId' --output text)
for i in $(seq 1 20); do s=$(aws --profile botpile --region $R ssm get-command-invocation --command-id "$cid" --instance-id $I --query 'Status' --output text 2>/dev/null); case "$s" in Success|Failed) break;; esac; sleep 3; done
echo "status=$s"; aws --profile botpile --region $R ssm get-command-invocation --command-id "$cid" --instance-id $I --query 'StandardOutputContent' --output text
```
Expected: `status=Success` and output `1` (the `image_s3_key` column exists in the `staging` schema).

- [ ] **Step 3: Verify the failure path aborts (deliberate bad migration)**

Create a temporary invalid migration, run the script, confirm non-zero exit, then delete it (do NOT commit it):

```bash
cd ~/repos/nutrits/trees/ci-db-migration
printf 'SELECT this_is_not_valid_sql;\n' > server/migrations/9999_intentional_failure.sql
git add server/migrations/9999_intentional_failure.sql  # so the build-from-HEAD sha includes it
git commit -q -m "tmp: intentional failing migration (will be reverted)"
AWS_PROFILE=botpile AWS_DEFAULT_REGION=us-east-1 bash scripts/deploy-migrate.sh staging; echo "exit=$?"
# Expected: prints 'Migration FAILED', exit=1
git reset --hard HEAD~1   # remove the temp migration commit
```
Expected: the script prints `Migration FAILED (Failed)` with the Postgres error in stderr and `exit=1`. After `git reset --hard HEAD~1`, `git log --oneline -1` no longer shows the temp commit and `server/migrations/9999_intentional_failure.sql` is gone.

- [ ] **Step 4: Confirm staging is clean after the failure test**

```bash
cd ~/repos/nutrits/trees/ci-db-migration
ls server/migrations/   # 9999_intentional_failure.sql must NOT be present
AWS_PROFILE=botpile AWS_DEFAULT_REGION=us-east-1 bash scripts/deploy-migrate.sh staging; echo "exit=$?"
```
Expected: `exit=0` and "no pending migrations" (the bad migration was never recorded as applied because it errored, and the file is gone). The migrations tracking table is unaffected by the failed run.

---

## Rollout sequencing (post-merge — record in the finishing step)

Order matters when this lands:

1. **Infra first (Task 3) must be applied before the first `main` pipeline run**, or the migrate step fails on the bastion secret read. Because it fails *before* `deploy-server`, a too-early run is safe (no code deploys) — but apply infra first to avoid a red build.
2. Merging this branch to `main` is itself a `server/`-adjacent change, so the first `main` deploy will run `migrate` and apply the still-pending `0004_add_meal_image.sql` to the `production` schema — **self-healing the live "Failed to create meal" outage**.
3. Merge to `staging` first (after Task 4) to exercise the path in the lower environment before `main`.

---

## Self-Review

- **Spec coverage:** Pipeline placement + fail-before-deploy (Task 2); build/bundle/upload/SendCommand/poll execution flow (Task 1); bastion DB-secret + artifacts IAM and `/shared/db-secret-id` (Task 3, which also covers the infra grant the spec requires); schema mapping prod→`production`/staging→`staging` (Task 1 `schema_for_env`, Task 2 passes `~/.deploy-env`); idempotent re-run + no `embed.FS` (uses `-dir` on the shipped SQL, Task 1); error/failure handling (Task 1 poll branches + Task 4 Step 3); testing incl. staging e2e and deliberate-failure (Task 4); rollout/self-heal note (Rollout section). All spec sections map to a task.
- **Spec deviation:** the spec said bundle as `.zip` and "ensure `unzip` on the bastion." Investigation showed the bastion lacks `unzip` but has `tar`, and its `user_data` is `ignore_changes` (editing it would not update the live host). The plan therefore bundles as `.tar.gz` and drops the `unzip`/`user_data` change. The spec also did not call out that the bastion role needs S3 read on the artifacts bucket; the plan adds that grant (Task 3). These are strict improvements consistent with the design intent.
- **Placeholder scan:** no TBD/TODO; every code/command step contains concrete content.
- **Name/type consistency:** `schema_for_env`, `validate_env`, `main`, and the `BASH_SOURCE` guard are used identically across the script and its test; the inline IAM policy name `nutrits-shared-bastion-migrate`, role `nutrits-shared-bastion-role`, SSM params `/shared/bastion-instance-id` and `/shared/db-secret-id`, secret `<DB_ADMIN_SECRET_ID>`, and bundle path `migrate/<sha>/migrate.tgz` match between the script (Task 1), infra (Task 3), and validation (Task 4).
