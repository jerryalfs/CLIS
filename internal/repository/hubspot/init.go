// Package hubspot is the HubSpot adapter: it implements domain.MarketingSystem and
// domain.ChangeDecoder. Raw HubSpot payloads and property names never leave this package.
// The slice talks to FakeAPI (fakeapi.go) instead of the real REST API; swapping in a real
// HTTP client changes only this package.
package hubspot

import "time"

// Adapter translates between canonical types and the HubSpot API.
type Adapter struct {
	api         *FakeAPI
	callTimeout time.Duration
}

// New builds the adapter. callTimeout comes from config (hubspot.call_timeout) and bounds every
// single API call, inside whatever deadline the caller's context already carries.
func New(api *FakeAPI, callTimeout time.Duration) *Adapter {
	return &Adapter{api: api, callTimeout: callTimeout}
}
