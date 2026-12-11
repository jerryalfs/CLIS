package hubspot

// Company is the HubSpot company record as the fake API stores it (vendor shape, not canonical).
type Company struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Domain         string `json:"domain"`
	LifecycleStage string `json:"lifecyclestage"`
	CilsID         string `json:"cils_id,omitempty"`
}

// WebhookEvent is one item of a HubSpot webhook batch (vendor shape).
type WebhookEvent struct {
	EventID          int64  `json:"eventId"`
	SubscriptionID   int64  `json:"subscriptionId"`
	PortalID         int64  `json:"portalId"`
	OccurredAt       int64  `json:"occurredAt"`
	SubscriptionType string `json:"subscriptionType"`
	ObjectID         int64  `json:"objectId"`
	PropertyName     string `json:"propertyName"`
	PropertyValue    string `json:"propertyValue"`
}

// APIError mimics a HubSpot error response: an HTTP status and, for 429, the policy name
// ("TEN_SECONDLY_ROLLING" for the burst limit, "DAILY" for the daily limit).
type APIError struct {
	Status     int
	PolicyName string
	Message    string
	// TimedOut marks "the write committed but the response was lost" (EC-13).
	TimedOut bool
}

func (apiError *APIError) Error() string { return apiError.Message }

// FailureKind names one scripted failure of the fake API.
type FailureKind string

const (
	FailureRateLimited        FailureKind = "rate_limited"
	FailureDailyLimit         FailureKind = "daily_limit"
	FailureServerError        FailureKind = "server_error"
	FailureTimeoutAfterCommit FailureKind = "timeout_after_commit"
	FailureUnauthorized       FailureKind = "unauthorized"
)
