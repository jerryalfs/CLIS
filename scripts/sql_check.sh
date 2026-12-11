#!/usr/bin/env bash
# Checks every SQL statement of the Postgres store against a real database, without the Go
# driver. Usage: PGURI=postgres://cils:cils@localhost:5432/cils ./scripts/sql_check.sh
#   1. applies schema.sql twice (it must be idempotent)
#   2. PREPAREs every statement the store uses (type-checks them)
#   3. runs the idempotency scenarios and prints PASS or FAIL for each
set -euo pipefail
cd "$(dirname "$0")/.."
: "${PGURI:?set PGURI to a postgres connection string}"
prepared="$(mktemp)"
CILS_SQL_CHECK_FILE="$prepared" go test -count=1 -run TestWriteSQLCheckScript ./internal/repository/syncstore >/dev/null
export PGOPTIONS="-c client_min_messages=warning"
run() { psql "$PGURI" -v ON_ERROR_STOP=1 -qAt "$@"; }
expect() { # name, expected, actual
  if [[ "$2" == "$3" ]]; then echo "PASS $1"; else echo "FAIL $1: expected [$2] got [$3]"; exit 1; fi
}

run -c "DROP TABLE IF EXISTS inbox, identity_link, organization, deal, field_state, audit_log, outbox, review_case"
run -f internal/repository/syncstore/schema.sql
run -f internal/repository/syncstore/schema.sql
echo "PASS schema applies twice"
run -f "$prepared" -c "SELECT 1" >/dev/null
echo "PASS all $(grep -c '^PREPARE' "$prepared") statements prepare"

with_prepared() { { cat "$prepared"; echo "$1"; } | run; }

with_prepared "EXECUTE insert_inbox('sf:evt-1','salesforce','{}'); EXECUTE insert_inbox('sf:evt-1','salesforce','{}');" >/dev/null
expect "duplicate delivery stored once (EC-01)" 1 "$(run -c "SELECT count(*) FROM inbox WHERE dedupe_key='sf:evt-1'")"

# Two sessions claim at once: the first holds its row lock for 2s, the second must skip it.
run -c "INSERT INTO inbox (dedupe_key, source_system, change) VALUES ('sf:evt-2','salesforce','{}')"
{ cat "$prepared"; echo "BEGIN; EXECUTE claim_inbox(30); SELECT pg_sleep(2); COMMIT;"; } | run >/dev/null &
sleep 0.5
second="$(with_prepared "EXECUTE claim_inbox(30);" | cut -d'|' -f2)"
wait
expect "parallel workers claim different rows (SKIP LOCKED)" "sf:evt-2" "$second"
expect "leased rows are not claimed again" "" "$(with_prepared "EXECUTE claim_inbox(30);")"
run -c "UPDATE inbox SET lease_until = now() - interval '1 second'"
expect "expired lease is reclaimed with attempts+1 (crash recovery)" "2" "$(with_prepared "EXECUTE claim_inbox(30);" | cut -d'|' -f5)"

with_prepared "EXECUTE enqueue_outbox('set_lifecycle','org_a','hubspot','{\"stage\":\"customer\"}','k1',1,NULL,'inbox:1');
EXECUTE enqueue_outbox('set_lifecycle','org_a','hubspot','{\"stage\":\"customer\"}','k1',1,NULL,'inbox:1');
EXECUTE enqueue_outbox('publish_event','org_a','','{}','k2',3,NULL,'inbox:1');
EXECUTE enqueue_outbox('set_lifecycle','org_b','hubspot','{}','k3',1,now() + interval '1 hour','inbox:2');" >/dev/null
expect "same write queued once (outbox idempotency key)" 1 "$(run -c "SELECT count(*) FROM outbox WHERE idempotency_key='k1'")"
expect "claim takes due items in lane order, not future ones" "k1,k2" "$(with_prepared "EXECUTE claim_outbox(30, 10);" | cut -d'|' -f6 | sort | paste -sd,)"
k1_id="$(run -c "SELECT id FROM outbox WHERE idempotency_key='k1'")"
with_prepared "EXECUTE complete_outbox($k1_id,'done',NULL,'');" >/dev/null
expect "completed item is done with done_at" "done|t" "$(run -c "SELECT status, done_at IS NOT NULL FROM outbox WHERE idempotency_key='k1'")"

with_prepared "EXECUTE save_link('hubspot','company','9001','org_a','rule'); EXECUTE save_link('hubspot','company','9001','org_b','rule');" >/dev/null
expect "a vendor record keeps its first identity (EC-33)" "org_a" "$(with_prepared "EXECUTE lookup_link('hubspot','company','9001');")"

with_prepared "EXECUTE save_organization('org_a','acme.com','lead','{\"id\":\"org_a\"}',1);
EXECUTE save_deal('deal_1','org_a',10,'{\"outcome\":\"won\"}',1);
EXECUTE append_audit('org_a',NULL,'deal_changed','deal.outcome','','won','','salesforce','applied','inbox:1','');" >/dev/null
expect "deal outcomes read from JSON body" "won" "$(with_prepared "EXECUTE deal_outcomes('org_a');")"
expect "audit history readable" "deal_changed" "$(with_prepared "EXECUTE history('org_a');" | cut -d'|' -f4)"
echo "ALL SQL CHECKS PASSED"
