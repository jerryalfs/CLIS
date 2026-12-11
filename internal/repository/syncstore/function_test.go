package syncstore

import (
	"database/sql"
	"os"
	"slices"
	"strings"
	"testing"
)

// driverRegistered reports whether the pgx driver is compiled in (-tags postgres).
func driverRegistered() bool { return slices.Contains(sql.Drivers(), driverName) }

// allStatements lists every SQL statement, so the check script can PREPARE each one.
var allStatements = map[string]string{
	"insert_inbox": sqlInsertInbox, "claim_inbox": sqlClaimInbox, "claim_outbox": sqlClaimOutbox,
	"get_organization": sqlGetOrganization, "lock_organization": sqlLockOrganization, "save_organization": sqlSaveOrganization,
	"get_deal": sqlGetDeal, "save_deal": sqlSaveDeal, "deal_outcomes": sqlDealOutcomes,
	"lookup_link": sqlLookupLink, "link_of": sqlLinkOf, "save_link": sqlSaveLink,
	"get_field_state": sqlGetFieldState, "save_field_state": sqlSaveFieldState,
	"append_audit": sqlAppendAudit, "history": sqlHistory, "enqueue_outbox": sqlEnqueueOutbox,
	"complete_outbox": sqlCompleteOutbox, "open_review": sqlOpenReview, "finish_inbox": sqlFinishInbox,
	"inbox_counts": sqlInboxCounts, "outbox_counts": sqlOutboxCounts, "open_reviews": sqlOpenReviews,
}

// TestWriteSQLCheckScript writes "PREPARE name AS <statement>;" for every statement when
// CILS_SQL_CHECK_FILE is set. scripts/sql_check.sh runs it with psql against a real Postgres,
// which type-checks every statement without needing the Go driver.
func TestWriteSQLCheckScript(t *testing.T) {
	target := os.Getenv("CILS_SQL_CHECK_FILE")
	if target == "" {
		t.Skip("set CILS_SQL_CHECK_FILE to generate the psql check script")
	}
	var script strings.Builder
	for name, statement := range allStatements {
		script.WriteString("PREPARE " + name + " AS " + statement + ";\n")
	}
	if err := os.WriteFile(target, []byte(script.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
