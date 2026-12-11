package canonical

import (
	"errors"
	"time"
)

// SchemaVersion is the canonical contract version (DESIGN 3). Additive changes bump the minor.
const SchemaVersion = "1.0"

// LifecycleStage is an open enum: consumers must accept values they do not know (DESIGN 3).
type LifecycleStage string

const (
	StageUnspecified        LifecycleStage = ""
	StageSubscriber         LifecycleStage = "subscriber"
	StageLead               LifecycleStage = "lead"
	StageMarketingQualified LifecycleStage = "marketing_qualified"
	StageSalesQualified     LifecycleStage = "sales_qualified"
	StageOpportunity        LifecycleStage = "opportunity"
	StageCustomer           LifecycleStage = "customer"
	StageAdvocate           LifecycleStage = "advocate"
	StageOther              LifecycleStage = "other"
)

// DealStage is the neutral sales stage. "unclassified" keeps an unknown vendor stage honest:
// the outcome is still right, only the stage label is unknown (EC-48).
type DealStage string

const (
	DealDiscovery     DealStage = "discovery"
	DealQualification DealStage = "qualification"
	DealSolution      DealStage = "solution"
	DealProposal      DealStage = "proposal"
	DealNegotiation   DealStage = "negotiation"
	DealClosedWon     DealStage = "closed_won"
	DealClosedLost    DealStage = "closed_lost"
	DealUnclassified  DealStage = "unclassified"
)

// DealOutcome is what lifecycle rules read. It never depends on a stage label (EC-49).
type DealOutcome string

const (
	OutcomeOpen DealOutcome = "open"
	OutcomeWon  DealOutcome = "won"
	OutcomeLost DealOutcome = "lost"
)

// LifecycleReasonCode explains why a stage changed, in business words.
type LifecycleReasonCode string

const (
	ReasonMarketingSignal LifecycleReasonCode = "marketing_signal"
	ReasonDealOpened      LifecycleReasonCode = "deal_opened"
	ReasonDealWon         LifecycleReasonCode = "deal_won"
	ReasonDealsAllLost    LifecycleReasonCode = "deals_all_lost"
	ReasonSeeded          LifecycleReasonCode = "initial_load"
)

// LifecycleReason records the rule and the evidence behind a stage.
type LifecycleReason struct {
	Code        LifecycleReasonCode `json:"code"`
	RuleID      string              `json:"rule_id"`
	EvidenceRef string              `json:"evidence_ref,omitempty"`
}

// LifecycleState is a stage plus when and why it was set.
type LifecycleState struct {
	Stage     LifecycleStage  `json:"stage"`
	ChangedAt time.Time       `json:"changed_at"`
	Reason    LifecycleReason `json:"reason"`
}

// Extensions carries allow-listed vendor data with no canonical meaning, by namespace.
// It is unstable for consumers, and core logic must never branch on it (DESIGN 3).
type Extensions map[string]map[string]string

// Organization is a company we sell to, identified by its registrable domain.
type Organization struct {
	ID            string         `json:"id"`
	DisplayName   string         `json:"display_name"`
	PrimaryDomain string         `json:"primary_domain,omitempty"`
	Lifecycle     LifecycleState `json:"lifecycle"`
	Status        string         `json:"status"`
	Extensions    Extensions     `json:"extensions,omitempty"`
	Version       int64          `json:"version"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// Money is an amount in minor units (no floats) with an ISO 4217 currency.
type Money struct {
	MinorUnits int64  `json:"minor_units"`
	Currency   string `json:"currency"`
}

// Deal is one sales opportunity. Outcome is authoritative for lifecycle.
type Deal struct {
	ID             string      `json:"id"`
	Name           string      `json:"name,omitempty"`
	OrganizationID string      `json:"organization_id"`
	Amount         *Money      `json:"amount,omitempty"`
	Stage          DealStage   `json:"stage"`
	Outcome        DealOutcome `json:"outcome"`
	Extensions     Extensions  `json:"extensions,omitempty"`
	Version        int64       `json:"version"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

// EventSubject names what an event is about.
type EventSubject struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// Event is the published envelope (DESIGN 4). Sequence is the subject's canonical version,
// so consumers can drop anything at or below what they already processed.
type Event struct {
	EventID       string         `json:"event_id"`
	EventType     string         `json:"event_type"`
	SchemaVersion string         `json:"schema_version"`
	OccurredAt    time.Time      `json:"occurred_at"`
	Subject       EventSubject   `json:"subject"`
	Sequence      int64          `json:"sequence"`
	CorrelationID string         `json:"correlation_id"`
	Data          map[string]any `json:"data"`
}

// Event types use business vocabulary, never vendor words.
const (
	EventCustomerLifecycleChanged = "CustomerLifecycleChanged"
	EventDealWon                  = "DealWon"
)

// ErrUnknownEnum marks a value outside the canonical vocabulary. Callers keep the raw value
// aside and never guess (EC-48).
var ErrUnknownEnum = errors.New("unknown enum value")
