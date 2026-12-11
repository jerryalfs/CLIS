package memstore

import (
	"context"

	"github.com/jery/cils/internal/domain"
)

func newTables() *tables {
	return &tables{
		inboxKeys: map[string]bool{}, links: map[domain.RecordRef]string{},
		organizations: map[string]domain.OrganizationState{}, deals: map[string]domain.DealState{},
		fields: map[fieldKey]domain.FieldState{}, outboxKeys: map[string]bool{},
	}
}

// clone copies every table so a failed transaction can be rolled back. Inbox and outbox rows
// are pointers, so they are copied one by one.
func (source *tables) clone() *tables {
	copied := newTables()
	copied.nextID = source.nextID
	for _, row := range source.inbox {
		rowCopy := *row
		copied.inbox = append(copied.inbox, &rowCopy)
	}
	for _, row := range source.outbox {
		rowCopy := *row
		copied.outbox = append(copied.outbox, &rowCopy)
	}
	for key, value := range source.inboxKeys {
		copied.inboxKeys[key] = value
	}
	for key, value := range source.outboxKeys {
		copied.outboxKeys[key] = value
	}
	for key, value := range source.links {
		copied.links[key] = value
	}
	for key, value := range source.organizations {
		copied.organizations[key] = value
	}
	for key, value := range source.deals {
		copied.deals[key] = value
	}
	for key, value := range source.fields {
		copied.fields[key] = value
	}
	copied.audit = append(copied.audit, source.audit...)
	copied.reviews = append(copied.reviews, source.reviews...)
	return copied
}

// newID hands out increasing ids, like a database sequence.
func (data *tables) newID() int64 {
	data.nextID++
	return data.nextID
}

// linkOf finds the record of one system linked to a canonical id.
func (data *tables) linkOf(canonicalID string, system domain.SystemName) (domain.RecordRef, bool) {
	for ref, linkedID := range data.links {
		if linkedID == canonicalID && ref.System == system {
			return ref, true
		}
	}
	return domain.RecordRef{}, false
}

// alive returns the context error so the in-memory store honours deadlines like a database.
func alive(ctx context.Context) error { return ctx.Err() }
