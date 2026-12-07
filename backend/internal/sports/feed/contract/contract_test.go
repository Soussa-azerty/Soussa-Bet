package contract_test

import (
	"testing"
	"time"

	"soussabet/backend/internal/sports/feed/contract"
	"soussabet/backend/internal/sports/feed/fake"
)

func TestFakeFeedContract(t *testing.T) {
	contract.RunFeedContract(t, func(*testing.T) contract.Harness {
		f := fake.New(fake.Matches(time.Date(2026, 11, 24, 19, 0, 0, 0, time.UTC)))
		return contract.Harness{Feed: f, Disconnect: f.Disconnect, Done: f.Done()}
	})
}
