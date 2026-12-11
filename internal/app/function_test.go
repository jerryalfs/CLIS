package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jery/cils/internal/repository/hubspot"
)

// endToEnd is one running service behind a real HTTP server, memory store, fake vendors.
type endToEnd struct {
	t       *testing.T
	server  *httptest.Server
	hubspot *hubspot.FakeAPI
}

func startEndToEnd(t *testing.T) *endToEnd {
	t.Helper()
	application, err := New(context.Background(), testConfig(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { application.Worker.Run(ctx); close(done) }()
	server := httptest.NewServer(application.Handler)
	t.Cleanup(func() { cancel(); <-done; server.Close() })
	return &endToEnd{t: t, server: server, hubspot: application.HubSpot}
}

// post sends a body and returns the status and decoded JSON.
func (run *endToEnd) post(path string, body []byte) (int, map[string]any) {
	response, err := http.Post(run.server.URL+path, "application/json", bytes.NewReader(body))
	if err != nil {
		run.t.Fatal(err)
	}
	defer response.Body.Close()
	decoded := map[string]any{}
	_ = json.NewDecoder(response.Body).Decode(&decoded)
	return response.StatusCode, decoded
}

// get returns the raw body of a GET.
func (run *endToEnd) get(path string) string {
	response, err := http.Get(run.server.URL + path)
	if err != nil {
		run.t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return string(body)
}

// eventually polls a condition for up to 3 seconds: the worker runs asynchronously.
func (run *endToEnd) eventually(description string, condition func() bool) {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	run.t.Fatalf("timed out waiting for: %s", description)
}

// companyStage returns the fake HubSpot stage of the company carrying a canonical id or id.
func (run *endToEnd) companyStage(companyID, cilsID string) string {
	for _, company := range run.hubspot.Companies() {
		if company.ID == companyID || (cilsID != "" && company.CilsID == cilsID) {
			return company.LifecycleStage
		}
	}
	return ""
}

// closedWonEvent is the recorded Salesforce fixture, re-pointed at another account and event id.
func closedWonEvent(t *testing.T, accountID, eventUUID string) []byte {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "salesforce_opportunity_closed_won.json"))
	if err != nil {
		t.Fatal(err)
	}
	replaced := strings.ReplaceAll(string(fixture), "001xx000003Acme1", accountID)
	replaced = strings.ReplaceAll(replaced, "006xx000001Won01", "006"+accountID) // one opportunity per account
	return []byte(strings.ReplaceAll(replaced, "6f1c2e8a-1b2c-4d5e-9f00-closedwon0001", eventUUID))
}

// TestEndToEnd runs the brief's scenarios through HTTP, the worker, the usecases, the store and
// the fake vendors: everything except a real network and a real database.
func TestEndToEnd(t *testing.T) {
	testCases := []struct {
		name string
		run  func(run *endToEnd)
	}{
		{"closed won updates HubSpot, duplicate delivery is ignored", func(run *endToEnd) {
			event := closedWonEvent(t, "001xx000003Acme1", "evt-acme")
			if status, body := run.post("/v1/intake/salesforce", event); status != 202 || body["accepted"] != 1.0 {
				t.Fatalf("first delivery: %d %v", status, body)
			}
			if status, body := run.post("/v1/intake/salesforce", event); status != 202 || body["duplicates"] != 1.0 {
				t.Fatalf("duplicate delivery: %d %v", status, body)
			}
			run.eventually("Acme is customer in HubSpot", func() bool { return run.companyStage("9001", "") == "customer" })
			run.eventually("history shows the write", func() bool { return strings.Contains(run.get("/v1/records/org_acme/history"), "written_to_vendor") })
			if explain := run.get("/v1/records/org_acme/explain"); !strings.Contains(explain, "matches") {
				t.Fatalf("explain: %s", explain)
			}
			if organization := run.get("/v1/organizations/org_acme"); !strings.Contains(organization, `"stage":"customer"`) || strings.Contains(organization, "001xx") {
				t.Fatalf("organization must be customer and carry no vendor id: %s", organization)
			}
		}},
		{"HubSpot 429 twice, then success; company created once", func(run *endToEnd) {
			run.post("/v1/dev/hubspot/failures", []byte(`{"failures":["rate_limited","rate_limited"]}`))
			run.post("/v1/intake/salesforce", closedWonEvent(t, "001xx000003Nova1", "evt-nova"))
			run.eventually("Nova is customer in HubSpot", func() bool { return run.companyStage("", "org_nova") == "customer" })
			if history := run.get("/v1/records/org_nova/history"); !strings.Contains(history, "retry_scheduled") {
				t.Fatalf("history must show the retries: %s", history)
			}
			created := 0
			for _, company := range run.hubspot.Companies() {
				if company.CilsID == "org_nova" {
					created++
				}
			}
			if created != 1 {
				t.Fatalf("expected one Nova company, got %d", created)
			}
		}},
		{"two HubSpot companies share the domain: review, nothing written", func(run *endToEnd) {
			run.post("/v1/intake/salesforce", closedWonEvent(t, "001xx000003Twin1", "evt-twin"))
			run.eventually("review case opened", func() bool { return strings.Contains(run.get("/v1/health/sync"), `"open_reviews":1`) })
			if run.companyStage("9101", "") != "opportunity" || run.companyStage("9102", "") != "lead" {
				t.Fatal("ambiguous companies must not be touched")
			}
		}},
		{"manual customer in HubSpot is reverted and explained (EC-43)", func(run *endToEnd) {
			// A marketer sets "customer" by hand; HubSpot then sends the webhook in the fixture.
			if err := run.hubspot.UpdateLifecycle(context.Background(), "9001", "customer"); err != nil {
				t.Fatal(err)
			}
			fixture, _ := os.ReadFile(filepath.Join("..", "..", "testdata", "hubspot_webhook_company_change.json"))
			run.post("/v1/intake/hubspot", fixture)
			run.eventually("conflict is audited", func() bool { return strings.Contains(run.get("/v1/records/org_acme/history"), "conflict_reasserted") })
			// Back to opportunity needs HubSpot's clear-then-set, because it only moves forward.
			run.eventually("HubSpot is back to opportunity", func() bool { return run.companyStage("9001", "") == "opportunity" })
			if explain := run.get("/v1/records/org_acme/explain"); !strings.Contains(explain, "only Salesforce deals") {
				t.Fatalf("explain must name the rule: %s", explain)
			}
		}},
		{"unknown system and bad payload are rejected", func(run *endToEnd) {
			if status, _ := run.post("/v1/intake/billing", []byte(`{}`)); status != 400 {
				t.Fatalf("unknown system: %d", status)
			}
			if status, _ := run.post("/v1/intake/salesforce", []byte(`{`)); status != 400 {
				t.Fatalf("bad payload: %d", status)
			}
		}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testCase.run(startEndToEnd(t))
		})
	}
}
