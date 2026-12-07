package contract_test

import (
	"testing"
	"time"

	"soussabet/backend/internal/casino/contract"
	"soussabet/backend/internal/casino/fake"
)

func TestFakeAggregatorContract(t *testing.T) {
	contract.RunAggregatorContract(t, func(*testing.T) contract.Harness {
		now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
		f := &fake.Fake{Secret: []byte("contract-test-signing-key-32byte"), Now: func() time.Time { return now }}
		return contract.Harness{Aggregator: f, Deliver: f.Callback, Now: f.Now}
	})
}

func TestFakeWithoutRTPControlContract(t *testing.T) {
	contract.RunAggregatorContract(t, func(*testing.T) contract.Harness {
		now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
		f := &fake.Fake{Secret: []byte("contract-test-signing-key-32byte"), Now: func() time.Time { return now }, NoRTP: true}
		return contract.Harness{Aggregator: f, Deliver: f.Callback, Now: f.Now}
	})
}
