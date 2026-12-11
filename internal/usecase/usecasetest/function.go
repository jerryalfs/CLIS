package usecasetest

import (
	"context"
	"strconv"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// NewClock starts a clock at a fixed instant.
func NewClock() *Clock { return &Clock{now: time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)} }

// Now returns the current fake time.
func (clock *Clock) Now() time.Time {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	return clock.now
}

// Advance moves time forward, for leases and retry delays.
func (clock *Clock) Advance(step time.Duration) {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	clock.now = clock.now.Add(step)
}

// NewFakeMarketing seeds companies.
func NewFakeMarketing(companies ...FakeCompany) *FakeMarketing {
	fake := &FakeMarketing{Companies: map[string]*FakeCompany{}, nextID: 500}
	for _, company := range companies {
		stored := company
		fake.Companies[company.ID] = &stored
	}
	return fake
}

// System names the fake as HubSpot so cross-reference lookups match production.
func (fake *FakeMarketing) System() domain.SystemName { return domain.SystemHubSpot }

// nextFailure pops the next scripted error.
func (fake *FakeMarketing) nextFailure() error {
	if len(fake.Failures) == 0 {
		return nil
	}
	failure := fake.Failures[0]
	fake.Failures = fake.Failures[1:]
	return failure
}

// FindOrganizationsByDomain returns every company with the domain.
func (fake *FakeMarketing) FindOrganizationsByDomain(ctx context.Context, primaryDomain string) ([]domain.RecordRef, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if err := fake.nextFailure(); err != nil {
		return nil, err
	}
	var refs []domain.RecordRef
	for _, company := range fake.Companies {
		if company.Domain == primaryDomain {
			refs = append(refs, Ref(company.ID))
		}
	}
	return refs, ctx.Err()
}

// UpsertOrganization creates or updates by canonical id. A scripted domain.ErrTimeout is
// returned after the write, like a lost response.
func (fake *FakeMarketing) UpsertOrganization(ctx context.Context, organization canonical.Organization) (domain.RecordRef, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	failure := fake.nextFailure()
	if failure != nil && failure != domain.ErrTimeout {
		return domain.RecordRef{}, failure
	}
	for _, company := range fake.Companies {
		if company.CilsID == organization.ID {
			return Ref(company.ID), failure
		}
	}
	fake.nextID++
	created := &FakeCompany{ID: strconv.Itoa(fake.nextID), Domain: organization.PrimaryDomain, CilsID: organization.ID}
	fake.Companies[created.ID] = created
	return Ref(created.ID), failure
}

// SetLifecycleStage writes the stage unless a failure is scripted.
func (fake *FakeMarketing) SetLifecycleStage(ctx context.Context, ref domain.RecordRef, stage canonical.LifecycleStage) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.WriteCalls++
	if err := fake.nextFailure(); err != nil {
		return err
	}
	company, found := fake.Companies[ref.ExternalID]
	if !found {
		return domain.ErrNotFound
	}
	company.Stage = stage
	return ctx.Err()
}

// Stage reads a company's stage for assertions.
func (fake *FakeMarketing) Stage(companyID string) canonical.LifecycleStage {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.Companies[companyID].Stage
}

// Ref builds a HubSpot company reference.
func Ref(companyID string) domain.RecordRef {
	return domain.RecordRef{System: domain.SystemHubSpot, ObjectType: "company", ExternalID: companyID}
}
