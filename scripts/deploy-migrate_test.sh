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
