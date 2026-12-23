package payment

import "testing"
import "fmt"

func TestAuthorise(t *testing.T) {
	result, _ := NewAuthorisationService(100).Authorise(10, "", 0)
	expected := Authorisation{true, "Payment authorised"}
	if result != expected {
		t.Errorf("Authorise returned unexpected result: got %v want %v",
			result, expected)
	}
}

func TestFailOverCertainAmount(t *testing.T) {
	declineAmount := float32(10)
	result, _ := NewAuthorisationService(declineAmount).Authorise(100, "USD", 1)
	expected := Authorisation{false, fmt.Sprintf("Payment declined: amount exceeds %.2f", declineAmount)}
	if result != expected {
		t.Errorf("Authorise returned unexpected result: got %v want %v",
			result, expected)
	}
}

func TestFailIfAmountIsZero(t *testing.T) {
	_, err := NewAuthorisationService(10).Authorise(0, "", 0)
	_, ok := err.(error)
	if !ok {
		t.Errorf("Authorise returned unexpected result: got %v want %v",
			err, "Zero payment")
	}
}

func TestFailIfAmountNegative(t *testing.T) {
	_, err := NewAuthorisationService(10).Authorise(-1, "", 0)
	_, ok := err.(error)
	if !ok {
		t.Errorf("Authorise returned unexpected result: got %v want %v",
			err, "Negative payment")
	}
}

// The $100 limit applies to the US dollar value, so the same basket behaves the same in every currency.
func TestLimitIsAppliedInUsdForOtherCurrencies(t *testing.T) {
	s := NewAuthorisationService(100)
	// Holy for a member in INR: 7469.25 / 83 = 89.99 USD -> authorised
	if result, err := s.Authorise(7469.25, "INR", 83); err != nil || !result.Authorised {
		t.Errorf("INR 7469.25 at 83: want authorised, got %v, %v", result, err)
	}
	// Holy for a non-member in INR: 8713.34 / 83 = 104.98 USD -> declined, naming the currency
	result, err := s.Authorise(8713.34, "inr", 83)
	if err != nil || result.Authorised {
		t.Errorf("INR 8713.34 at 83: want declined, got %v, %v", result, err)
	}
	if result.Message != "Payment declined: amount 8713.34 INR exceeds 100.00 USD" {
		t.Errorf("decline message: got %q", result.Message)
	}
	// 95 EUR at 0.92 = 103.26 USD -> declined although 95 < 100
	if result, _ := s.Authorise(95, "EUR", 0.92); result.Authorised {
		t.Errorf("EUR 95 at 0.92 should be declined (103.26 USD)")
	}
}

func TestUnknownCurrencyOrMissingRateIsRefused(t *testing.T) {
	s := NewAuthorisationService(100)
	if _, err := s.Authorise(10, "JPY", 150); err != ErrInvalidCurrency {
		t.Errorf("JPY: want ErrInvalidCurrency, got %v", err)
	}
	if _, err := s.Authorise(10, "EUR", 0); err != ErrInvalidCurrency {
		t.Errorf("EUR without a rate: want ErrInvalidCurrency, got %v", err)
	}
}
