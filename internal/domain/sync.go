package domain

import (
	"strconv"
	"time"

	"github.com/jery/cils/internal/domain/canonical"
)

// SystemName names a connected system in the identity cross-reference.
type SystemName string

const (
	SystemSalesforce SystemName = "salesforce"
	SystemHubSpot    SystemName = "hubspot"
)

// RecordRef points at one vendor record. ExternalID is opaque to every usecase; vendor ids live
// only here and in the cross-reference, never in the canonical model, the API or events.
type RecordRef struct {
	System     SystemName `json:"system"`
	ObjectType string     `json:"object_type"`
	ExternalID string     `json:"external_id"`
}

// ChangeKind says which business fact a vendor change carries.
type ChangeKind string

const (
	ChangeDeal               ChangeKind = "deal_changed"
	ChangeMarketingLifecycle ChangeKind = "marketing_lifecycle_changed"
)

// Change is a vendor change already translated to canonical terms by an adapter.
// SourceVersion is monotonic within one source record (Salesforce commit number, HubSpot
// occurred-at), so stale and out-of-order changes are detected without comparing clocks across
// vendors (DESIGN 2).
type Change struct {
	Kind            ChangeKind               `json:"kind"`
	DedupeKey       string                   `json:"dedupe_key"`
	Source          RecordRef                `json:"source"`
	SourceVersion   int64                    `json:"source_version"`
	OccurredAt      time.Time                `json:"occurred_at"`
	OrganizationRef RecordRef                `json:"organization_ref,omitempty"`
	Deal            *canonical.Deal          `json:"deal,omitempty"`
	LifecycleStage  canonical.LifecycleStage `json:"lifecycle_stage,omitempty"`
	UnknownValue    string                   `json:"unknown_value,omitempty"`
}

// InboxStatus is where an inbound change ended (see docs/diagrams/change_states.png).
type InboxStatus string

const (
	InboxReceived    InboxStatus = "received"
	InboxProcessing  InboxStatus = "processing"
	InboxApplied     InboxStatus = "applied"
	InboxSkipped     InboxStatus = "skipped"
	InboxNeedsReview InboxStatus = "needs_review"
	InboxFailed      InboxStatus = "failed"
)

// InboxItem is one stored inbound change.
type InboxItem struct {
	ID        int64
	DedupeKey string
	System    SystemName
	Change    Change
	Attempts  int
	Status    InboxStatus
}

// CorrelationID ties every log line, audit entry and outbox item back to this inbox item.
func (item InboxItem) CorrelationID() string { return "inbox:" + strconv.FormatInt(item.ID, 10) }

// AuditAction names a decision in a record's story.
type AuditAction string

const (
	AuditDealChanged      AuditAction = "deal_changed"
	AuditLifecycleChanged AuditAction = "lifecycle_changed"
	AuditLifecycleSame    AuditAction = "lifecycle_unchanged"
	AuditSkippedStale     AuditAction = "skipped_stale"
	AuditSkippedEcho      AuditAction = "skipped_echo"
	AuditSkippedNoChange  AuditAction = "skipped_no_change"
	AuditMarketingSignal  AuditAction = "marketing_signal_accepted"
	AuditConflict         AuditAction = "conflict_reasserted"
	AuditUnknownValue     AuditAction = "unknown_vendor_value"
	AuditIdentityLinked   AuditAction = "identity_linked"
	AuditNeedsReview      AuditAction = "needs_review"
	AuditWritten          AuditAction = "written_to_vendor"
	AuditRetryScheduled   AuditAction = "retry_scheduled"
	AuditPausedDailyLimit AuditAction = "paused_daily_limit"
	AuditDeadLettered     AuditAction = "dead_lettered"
	AuditEventPublished   AuditAction = "event_published"
	AuditSeeded           AuditAction = "seeded"
)

// AuditEntry is one append-only line of a record's story.
type AuditEntry struct {
	ID            int64       `json:"id"`
	CanonicalID   string      `json:"canonical_id"`
	At            time.Time   `json:"at"`
	Action        AuditAction `json:"action"`
	Field         string      `json:"field,omitempty"`
	Before        string      `json:"before,omitempty"`
	After         string      `json:"after,omitempty"`
	RuleID        string      `json:"rule_id,omitempty"`
	System        SystemName  `json:"system,omitempty"`
	Result        string      `json:"result,omitempty"`
	CorrelationID string      `json:"correlation_id,omitempty"`
	Detail        string      `json:"detail,omitempty"`
}

// ReviewCase is a decision the rules refuse to guess.
type ReviewCase struct {
	ID          int64     `json:"id"`
	CanonicalID string    `json:"canonical_id"`
	Kind        string    `json:"kind"`
	Detail      string    `json:"detail"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

// DealState is the canonical deal plus the source version it was built from.
type DealState struct {
	Deal          canonical.Deal
	SourceVersion int64
}

// HealthCounts summarizes queues for the health endpoint and alerts.
type HealthCounts struct {
	Inbox       map[string]int `json:"inbox"`
	Outbox      map[string]int `json:"outbox"`
	OpenReviews int            `json:"open_reviews"`
}

// IntakeResult says what happened to one delivery from a vendor.
type IntakeResult struct {
	Accepted   int `json:"accepted"`
	Duplicates int `json:"duplicates"`
}
