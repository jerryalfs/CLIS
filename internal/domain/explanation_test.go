package domain

import (
	"strings"
	"testing"
)

// TestSummarize covers each branch of the plain-English explanation.
func TestSummarize(t *testing.T) {
	testCases := []struct {
		name        string
		explanation Explanation
		expected    string
	}{
		{"manual edit reverted", Explanation{System: "hubspot", CanonicalValue: "opportunity", LastSeenValue: "customer", LastWrittenValue: "opportunity", ConflictCount: 1}, "only Salesforce deals"},
		{"marketing signal outranked by deals", Explanation{System: "hubspot", CanonicalValue: "customer", LastSeenValue: "lead", LastWrittenValue: "customer"}, "deal facts outrank it"},
		{"in sync", Explanation{System: "hubspot", CanonicalValue: "customer", LastWrittenValue: "customer"}, "HubSpot matches"},
		{"never written", Explanation{System: "hubspot", CanonicalValue: "customer"}, "has not written"},
		{"stage moved since last write", Explanation{System: "hubspot", CanonicalValue: "customer", LastWrittenValue: "lead"}, "queued or retrying"},
		{"unknown system keeps its raw name", Explanation{System: "billing", CanonicalValue: "customer", LastWrittenValue: "customer"}, "billing matches"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if summary := testCase.explanation.Summarize(); !strings.Contains(summary, testCase.expected) {
				t.Fatalf("summary %q lacks %q", summary, testCase.expected)
			}
		})
	}
	if _, found := OwnerRuleFor("industry"); found {
		t.Fatal("industry is not explainable in the slice")
	}
}
