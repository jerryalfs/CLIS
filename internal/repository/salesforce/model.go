package salesforce

// StageMetadata mirrors one OpportunityStage row: label plus the "is closed" and "is won" flags.
type StageMetadata struct {
	Label    string `json:"MasterLabel"`
	IsClosed bool   `json:"IsClosed"`
	IsWon    bool   `json:"IsWon"`
}

// ChangeEventHeader is the CDC header (vendor shape).
type ChangeEventHeader struct {
	EntityName    string   `json:"entityName"`
	ChangeType    string   `json:"changeType"`
	RecordIDs     []string `json:"recordIds"`
	CommitNumber  int64    `json:"commitNumber"`
	CommitStampMs int64    `json:"commitTimestamp"`
}

// OpportunityChangeEvent is one Opportunity CDC event (vendor shape, trimmed to what we map).
type OpportunityChangeEvent struct {
	Header          ChangeEventHeader `json:"ChangeEventHeader"`
	EventUUID       string            `json:"EventUuid"`
	Name            string            `json:"Name"`
	StageName       string            `json:"StageName"`
	AccountID       string            `json:"AccountId"`
	Amount          *float64          `json:"Amount"`
	CurrencyIsoCode string            `json:"CurrencyIsoCode"`
}
