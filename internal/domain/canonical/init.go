// Package canonical is the vendor-neutral business model: the language the PBC speaks to every
// consumer. Nothing here may carry a Salesforce or HubSpot id, field name or enum value
// (DESIGN 3). An architecture test enforces that this package imports nothing internal.
package canonical

// lifecycleRank orders the ranked lifecycle stages. "other" and the zero value are unranked.
var lifecycleRank = map[LifecycleStage]int{
	StageSubscriber:         1,
	StageLead:               2,
	StageMarketingQualified: 3,
	StageSalesQualified:     4,
	StageOpportunity:        5,
	StageCustomer:           6,
	StageAdvocate:           7,
}
