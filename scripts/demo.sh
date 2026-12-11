#!/usr/bin/env bash
# Walks through the brief's scenarios against a running service (make run-memory or make run-postgres).
# Each step prints what it shows. Only invented demo data is used.
set -euo pipefail
cd "$(dirname "$0")/.."
BASE="${BASE:-http://localhost:8080}"
# fixture ACCOUNT EVENT_ID: the recorded Closed Won event, re-pointed at another account, with its
# own opportunity id and event id (each scenario is a different deal).
fixture() { sed -e "s/001xx000003Acme1/$1/" -e "s/006xx000001Won01/006$1/" -e "s/6f1c2e8a-1b2c-4d5e-9f00-closedwon0001/$2/" testdata/salesforce_opportunity_closed_won.json; }
step() { printf '\n== %s\n' "$1"; }
pause() { sleep "${1:-1}"; }

step "1. Health before anything happens"
curl -s "$BASE/v1/health/sync"; echo

step "2. Acme's deal is Closed Won in Salesforce (change event delivered)"
fixture 001xx000003Acme1 evt-acme | curl -s -X POST "$BASE/v1/intake/salesforce" --data-binary @-; echo

step "3. The same event delivered again is recognized as a duplicate"
fixture 001xx000003Acme1 evt-acme | curl -s -X POST "$BASE/v1/intake/salesforce" --data-binary @-; echo
pause

step "4. Acme in HubSpot is now customer; canonical record has no vendor ids"
curl -s "$BASE/v1/dev/hubspot/companies"; echo
curl -s "$BASE/v1/organizations/org_acme"; echo

step "5. HubSpot rate-limits twice; Nova (no HubSpot company yet) still ends up customer, created once"
curl -s -X POST "$BASE/v1/dev/hubspot/failures" -d '{"failures":["rate_limited","rate_limited"]}'; echo
fixture 001xx000003Nova1 evt-nova | curl -s -X POST "$BASE/v1/intake/salesforce" --data-binary @-; echo
pause 3
curl -s "$BASE/v1/records/org_nova/history"; echo

step "6. Twin Brands: two HubSpot companies share the domain, so a steward must decide"
fixture 001xx000003Twin1 evt-twin | curl -s -X POST "$BASE/v1/intake/salesforce" --data-binary @-; echo
pause
curl -s "$BASE/v1/health/sync"; echo

step "7. A marketer sets Nova back to lead in HubSpot (a newer webhook)"
nova_id="$(curl -s "$BASE/v1/dev/hubspot/companies" | tr '{' '\n' | grep org_nova | sed 's/.*"id":"\([0-9]*\)".*/\1/')"
curl -s -X POST "$BASE/v1/intake/hubspot" --data-binary "[{\"eventId\":7,\"subscriptionId\":1,\"portalId\":555,\"occurredAt\":$(date +%s)000,\"subscriptionType\":\"company.propertyChange\",\"objectId\":$nova_id,\"propertyName\":\"lifecyclestage\",\"propertyValue\":\"lead\"}]"; echo
pause 2

step "8. Why is Nova different in HubSpot? (one call answers it)"
curl -s "$BASE/v1/records/org_nova/explain"; echo
