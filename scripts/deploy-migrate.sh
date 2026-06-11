#!/usr/bin/env bash
# Build the migrate tool, bundle it with the SQL migrations, upload to S3,
# and run it against the environment's Aurora schema via SSM on the bastion.
#
# Usage: scripts/deploy-migrate.sh <staging|prod>
#
# Reuses the nutrits-ci-deploy IAM grants (S3 PutObject on nutrits-artifacts,
# ssm:SendCommand to the bastion, ssm:GetCommandInvocation, ssm:GetParameter
# on /shared/*). The bastion reads the DB-admin secret and reaches Aurora.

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
DB_HOST="$(echo "$CONFIG" | jq -r '.host')"
DB_PORT="$(echo "$CONFIG" | jq -r '.port')"
DB_USER="$(echo "$CONFIG" | jq -r '.username')"
DB_PASSWORD="$(echo "$CONFIG" | jq -r '.password')"
export DB_HOST DB_PORT DB_USER DB_PASSWORD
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
      --query 'Status' --output text 2>/dev/null || true)"
    case "$status" in
      Success)
        echo "Migration succeeded. Output:"
        aws ssm get-command-invocation --region "$AWS_REGION" \
          --command-id "$cmd_id" --instance-id "$instance_id" \
          --query 'StandardOutputContent' --output text || true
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
  set -euo pipefail
  main "$@"
fi
