package internal_test

import (
	"os/exec"
	"strings"
	"testing"
)

// TestDependencyRule enforces the layout's one rule on production code (go list excludes test
// files): every layer depends on domain, never on a sibling layer. Only app wires concretes.
//
//	domain/canonical  imports nothing internal (the published model)
//	domain            imports only domain/canonical and pkg
//	usecase/*         never imports repository, delivery or app (or config: values are injected)
//	repository/*      never imports usecase, delivery or app
//	delivery/*        never imports usecase, repository or app
func TestDependencyRule(t *testing.T) {
	const module = "github.com/jery/cils/internal/"
	testCases := []struct {
		packages  string
		forbidden []string
	}{
		{"./domain/canonical/...", []string{module + "usecase", module + "repository", module + "delivery", module + "app", module + "config"}},
		{"./domain", []string{module + "usecase", module + "repository", module + "delivery", module + "app", module + "config"}},
		{"./usecase/...", []string{module + "repository", module + "delivery", module + "app", module + "config"}},
		{"./repository/...", []string{module + "usecase", module + "delivery", module + "app"}},
		{"./delivery/...", []string{module + "usecase", module + "repository", module + "app"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.packages, func(t *testing.T) {
			output, err := exec.Command("go", "list", "-deps", testCase.packages).CombinedOutput()
			if err != nil {
				t.Fatalf("go list: %v\n%s", err, output)
			}
			for _, dependency := range strings.Fields(string(output)) {
				for _, forbidden := range testCase.forbidden {
					if strings.HasPrefix(dependency, forbidden) {
						t.Fatalf("%s depends on %s", testCase.packages, dependency)
					}
				}
			}
		})
	}
}

// TestCanonicalImportsNothingInternal: the published model stands alone.
func TestCanonicalImportsNothingInternal(t *testing.T) {
	output, err := exec.Command("go", "list", "-f", "{{join .Imports \"\\n\"}}", "./domain/canonical").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, output)
	}
	if strings.Contains(string(output), "github.com/jery/cils/") {
		t.Fatalf("canonical imports internal packages:\n%s", output)
	}
}

// TestCanonicalHasNoVendorWords: the published model's production code must not contain vendor
// identifiers or field names (brief red flag). Case-sensitive on purpose: the neutral type
// LifecycleStage is fine, HubSpot's property name lifecyclestage is not.
func TestCanonicalHasNoVendorWords(t *testing.T) {
	pattern := `"salesforce"|"hubspot"|hs_object_id|StageName|dealstage|lifecyclestage|AccountId|OpportunityId`
	output, err := exec.Command("grep", "-rnE", "--include=*.go", "--exclude=*_test.go", pattern, "domain/canonical").CombinedOutput()
	if err == nil {
		t.Fatalf("vendor words in canonical package:\n%s", output)
	}
}

// TestCoreHasNoVendorSchema: usecases and domain rules work on canonical types only. System
// names (salesforce, hubspot) may appear, because ownership rules name the systems; vendor field
// and object names may not. Those live only in repository adapters.
func TestCoreHasNoVendorSchema(t *testing.T) {
	pattern := `hs_object_id|hs_merged|StageName|dealstage|lifecyclestage|AccountId|OpportunityId|__c\b|"company"|"account"`
	// usecasetest is excluded: its fake plays the vendor's part in tests.
	output, err := exec.Command("grep", "-rnE", "--include=*.go", "--exclude=*_test.go", "--exclude-dir=usecasetest", pattern, "domain", "usecase").CombinedOutput()
	if err == nil {
		t.Fatalf("vendor schema words in core logic:\n%s", output)
	}
}

// TestDomainRulesArePure: rule files must not import context, I/O or time sources beyond the
// time type itself, so every rule stays a pure, table-testable function.
func TestDomainRulesArePure(t *testing.T) {
	for _, file := range []string{"organization.go", "field_state.go", "outbox.go", "identity.go", "explanation.go", "retry.go", "errors.go"} {
		output, err := exec.Command("grep", "-nE", `"(context|database/sql|net/http|os)"|time\.Now\(`, "domain/"+file).CombinedOutput()
		if err == nil {
			t.Fatalf("%s is not pure:\n%s", file, output)
		}
	}
}
