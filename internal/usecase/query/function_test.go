package query

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
	"github.com/jery/cils/internal/repository/memstore"
)

// TestExplain covers each summary branch and the unsupported-field and missing-record errors.
func TestExplain(t *testing.T) {
	testCases := []struct {
		name         string
		fieldState   *domain.FieldState
		canonicalID  string
		field        string
		expectedErr  error
		summaryWords string
	}{
		{"manual edit re-asserted", &domain.FieldState{LastSeenValue: "customer", LastWrittenValue: "opportunity", ConflictCount: 1}, "org_acme", "lifecycle_stage", nil, "only Salesforce deals"},
		{"marketing signal outranked by deals", &domain.FieldState{LastSeenValue: "lead", LastWrittenValue: "opportunity"}, "org_acme", "lifecycle_stage", nil, "deal facts outrank it"},
		{"in sync", &domain.FieldState{LastWrittenValue: "opportunity"}, "org_acme", "lifecycle_stage", nil, "HubSpot matches"},
		{"never written", nil, "org_acme", "lifecycle_stage", nil, "has not written"},
		{"stage moved since last write", &domain.FieldState{LastWrittenValue: "lead"}, "org_acme", "lifecycle_stage", nil, "queued or retrying"},
		{"unsupported field", nil, "org_acme", "industry", domain.ErrInvalid, ""},
		{"unknown record", nil, "org_missing", "lifecycle_stage", domain.ErrNotFound, ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			store := memstore.New(nil)
			_ = store.WithinTx(context.Background(), func(ctx context.Context, tx domain.SyncTx) error {
				_ = tx.SaveOrganization(ctx, domain.OrganizationState{Organization: canonical.Organization{ID: "org_acme", Lifecycle: canonical.LifecycleState{Stage: canonical.StageOpportunity}}})
				if testCase.fieldState != nil {
					state := *testCase.fieldState
					state.EntityID, state.Field, state.System = "org_acme", domain.FieldLifecycleStage, domain.SystemHubSpot
					return tx.SaveFieldState(ctx, state)
				}
				return nil
			})
			explanation, err := New(store).Explain(context.Background(), testCase.canonicalID, testCase.field, domain.SystemHubSpot)
			if !errors.Is(err, testCase.expectedErr) {
				t.Fatalf("expected %v, got %v", testCase.expectedErr, err)
			}
			if err == nil && !strings.Contains(explanation.Summary, testCase.summaryWords) {
				t.Fatalf("summary %q lacks %q", explanation.Summary, testCase.summaryWords)
			}
		})
	}
}

// TestHistoryAndGet: unknown ids are not found; known ids return their data.
func TestHistoryAndGet(t *testing.T) {
	store := memstore.New(nil)
	_ = store.WithinTx(context.Background(), func(ctx context.Context, tx domain.SyncTx) error {
		_ = tx.SaveOrganization(ctx, domain.OrganizationState{Organization: canonical.Organization{ID: "org_acme"}})
		return tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: "org_acme", Action: domain.AuditSeeded})
	})
	reader := New(store)
	if history, err := reader.History(context.Background(), "org_acme"); err != nil || len(history) != 1 {
		t.Fatalf("history %v %v", history, err)
	}
	if _, err := reader.History(context.Background(), "org_missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
	if organization, err := reader.GetOrganization(context.Background(), "org_acme"); err != nil || organization.ID != "org_acme" {
		t.Fatalf("get %v %v", organization, err)
	}
	if _, err := reader.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
}
