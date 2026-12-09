package services

import (
	"context"
	"errors"
	"testing"
)

func TestStripeModeFor(t *testing.T) {
	cases := []struct {
		key          string
		paymentsLive bool
		want         bool
	}{
		{"", false, false},
		{"sk_test_...", false, true}, // a test-key placeholder still selects test mode
		{"sk_test_abc", false, true},
		{"sk_test_abc", true, true},
		{"sk_live_abc", false, false}, // live key refused without PAYMENTS_LIVE
		{"sk_live_abc", true, true},
		{"rk_live_abc", true, false},
		{"whatever", true, false},
	}
	for _, c := range cases {
		if got := stripeModeFor(c.key, c.paymentsLive); got != c.want {
			t.Errorf("stripeModeFor(%q, %v) = %v, want %v", c.key, c.paymentsLive, got, c.want)
		}
	}
}

func TestCreatePaymentIntentInMockMode(t *testing.T) {
	s := NewPaymentService("sk_live_abc", "", false)
	if _, _, err := s.CreatePaymentIntent(context.Background(), 100); !errors.Is(err, ErrStripeDisabled) {
		t.Fatalf("CreatePaymentIntent with an ignored live key: err = %v, want ErrStripeDisabled", err)
	}
	if !s.VerifyPaymentIntent("pi_anything") {
		t.Fatal("mock mode should accept the confirmation, as before")
	}
}
