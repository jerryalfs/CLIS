package usecasetest

import (
	"sync"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// Clock is a manually advanced clock.
type Clock struct {
	mutex sync.Mutex
	now   time.Time
}

// FakeMarketing is an in-memory marketing system. Errors are scripted per call in order.
type FakeMarketing struct {
	mutex      sync.Mutex
	Companies  map[string]*FakeCompany
	Failures   []error
	nextID     int
	WriteCalls int
}

// FakeCompany is one record in FakeMarketing.
type FakeCompany struct {
	ID     string
	Domain string
	CilsID string
	Stage  canonical.LifecycleStage
}

var _ domain.MarketingSystem = (*FakeMarketing)(nil)
