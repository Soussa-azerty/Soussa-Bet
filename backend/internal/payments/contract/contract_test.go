package contract_test

import (
	"testing"
	"time"

	"soussabet/backend/internal/payments"
	"soussabet/backend/internal/payments/contract"
	"soussabet/backend/internal/payments/fake"
)

func TestFakeGatewayContract(t *testing.T) {
	contract.RunGatewayContract(t, func(*testing.T) contract.Harness {
		now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
		f := &fake.Fake{Secret: []byte("contract-test-signing-key-32byte"), Now: func() time.Time { return now }}
		return contract.Harness{Gateway: f, Deliver: f.Delivery, Now: f.Now}
	})
}

func TestFakeManualPayoutsContract(t *testing.T) {
	contract.RunGatewayContract(t, func(*testing.T) contract.Harness {
		now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
		f := &fake.Fake{Secret: []byte("contract-test-signing-key-32byte"), Now: func() time.Time { return now }, PayoutErr: payments.ErrManual}
		return contract.Harness{Gateway: f, Deliver: f.Delivery, Now: f.Now}
	})
}
