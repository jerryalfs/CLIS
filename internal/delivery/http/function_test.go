package http

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// fakeIntake and fakeQuery are hand-written doubles that also record whether the request
// context carried a deadline, proving the handler created it.
type fakeIntake struct {
	err         error
	sawDeadline bool
}

func (fake *fakeIntake) Accept(ctx context.Context, system domain.SystemName, raw []byte) (domain.IntakeResult, error) {
	_, fake.sawDeadline = ctx.Deadline()
	return domain.IntakeResult{Accepted: 1}, fake.err
}

type fakeQuery struct{ err error }

func (fake fakeQuery) GetOrganization(context.Context, string) (canonical.Organization, error) {
	return canonical.Organization{ID: "org_acme"}, fake.err
}
func (fake fakeQuery) History(context.Context, string) ([]domain.AuditEntry, error) {
	return []domain.AuditEntry{{Action: domain.AuditWritten}}, fake.err
}
func (fake fakeQuery) Explain(_ context.Context, id, field string, system domain.SystemName) (domain.Explanation, error) {
	return domain.Explanation{CanonicalID: id, Field: field, System: string(system)}, fake.err
}
func (fake fakeQuery) Health(context.Context) (domain.HealthCounts, error) {
	return domain.HealthCounts{}, fake.err
}

type fakeConsole struct{}

func (fakeConsole) Snapshot() any { return []string{"9001"} }
func (fakeConsole) ScriptFailures(kinds []string) error {
	if len(kinds) > 0 && kinds[0] == "bogus" {
		return errors.New("unknown failure kind")
	}
	return nil
}

// TestRoutes covers every route, error mapping and the dev console switch.
func TestRoutes(t *testing.T) {
	testCases := []struct {
		name           string
		method, path   string
		body           string
		intakeErr      error
		queryErr       error
		withConsole    bool
		expectedStatus int
		expectedBody   string
	}{
		{"health", "GET", "/v1/health/sync", "", nil, nil, false, 200, "schema_version"},
		{"organization", "GET", "/v1/organizations/org_acme", "", nil, nil, false, 200, "org_acme"},
		{"organization not found", "GET", "/v1/organizations/org_x", "", nil, domain.ErrNotFound, false, 404, "not found"},
		{"history", "GET", "/v1/records/org_acme/history", "", nil, nil, false, 200, "written_to_vendor"},
		{"explain defaults to lifecycle in hubspot", "GET", "/v1/records/org_acme/explain", "", nil, nil, false, 200, `"system":"hubspot"`},
		{"explain unsupported field", "GET", "/v1/records/org_acme/explain?field=industry", "", nil, domain.ErrInvalid, false, 400, "invalid"},
		{"intake accepted", "POST", "/v1/intake/salesforce", "{}", nil, nil, false, 202, `"accepted":1`},
		{"intake bad payload", "POST", "/v1/intake/salesforce", "{", domain.ErrInvalid, nil, false, 400, "invalid"},
		{"intake storage down makes vendor retry", "POST", "/v1/intake/hubspot", "[]", errors.New("db down"), nil, false, 503, "db down"},
		{"deadline becomes 504", "GET", "/v1/health/sync", "", nil, context.DeadlineExceeded, false, 504, "deadline"},
		{"wrong method", "DELETE", "/v1/health/sync", "", nil, nil, false, 405, ""},
		{"dev console off outside development", "GET", "/v1/dev/hubspot/companies", "", nil, nil, false, 404, ""},
		{"dev console lists companies", "GET", "/v1/dev/hubspot/companies", "", nil, nil, true, 200, "9001"},
		{"dev console scripts failures", "POST", "/v1/dev/hubspot/failures", `{"failures":["rate_limited"]}`, nil, nil, true, 202, "rate_limited"},
		{"dev console rejects unknown failure", "POST", "/v1/dev/hubspot/failures", `{"failures":["bogus"]}`, nil, nil, true, 400, "unknown"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var console DevConsole
			if testCase.withConsole {
				console = fakeConsole{}
			}
			intake := &fakeIntake{err: testCase.intakeErr}
			delivery := New(intake, fakeQuery{err: testCase.queryErr}, console, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
			recorder := httptest.NewRecorder()
			delivery.ServeHTTP(recorder, httptest.NewRequest(testCase.method, testCase.path, strings.NewReader(testCase.body)))
			if recorder.Code != testCase.expectedStatus || !strings.Contains(recorder.Body.String(), testCase.expectedBody) {
				t.Fatalf("expected %d with %q, got %d: %s", testCase.expectedStatus, testCase.expectedBody, recorder.Code, recorder.Body.String())
			}
			if strings.HasPrefix(testCase.path, "/v1/intake") && !intake.sawDeadline {
				t.Fatal("usecase did not receive a context deadline from the handler")
			}
			if recorder.Header().Get("X-Request-Id") == "" {
				t.Fatal("missing request id")
			}
		})
	}
}
