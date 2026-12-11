package intake

import (
	"context"
	"errors"
	"testing"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/repository/memstore"
)

// fakeDecoder returns fixed changes or an error.
type fakeDecoder struct {
	changes []domain.Change
	err     error
}

func (decoder fakeDecoder) DecodeChanges(context.Context, []byte) ([]domain.Change, error) {
	return decoder.changes, decoder.err
}

// TestAccept covers first delivery, duplicate delivery (EC-01), bad payload and unknown system.
func TestAccept(t *testing.T) {
	change := domain.Change{DedupeKey: "salesforce:evt-1"}
	testCases := []struct {
		name        string
		system      domain.SystemName
		decoder     fakeDecoder
		deliveries  int
		expected    domain.IntakeResult
		expectedErr error
	}{
		{"first delivery is accepted", domain.SystemSalesforce, fakeDecoder{changes: []domain.Change{change}}, 1, domain.IntakeResult{Accepted: 1}, nil},
		{"second delivery is a duplicate", domain.SystemSalesforce, fakeDecoder{changes: []domain.Change{change}}, 2, domain.IntakeResult{Duplicates: 1}, nil},
		{"bad payload is rejected", domain.SystemSalesforce, fakeDecoder{err: domain.ErrInvalid}, 1, domain.IntakeResult{}, domain.ErrInvalid},
		{"unknown system is rejected", "billing", fakeDecoder{}, 1, domain.IntakeResult{}, domain.ErrInvalid},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			intake := New(memstore.New(nil), map[domain.SystemName]domain.ChangeDecoder{domain.SystemSalesforce: testCase.decoder})
			var result domain.IntakeResult
			var err error
			for range testCase.deliveries {
				result, err = intake.Accept(context.Background(), testCase.system, []byte("{}"))
			}
			if !errors.Is(err, testCase.expectedErr) || result != testCase.expected {
				t.Fatalf("expected (%+v, %v), got (%+v, %v)", testCase.expected, testCase.expectedErr, result, err)
			}
		})
	}
}
