package payment

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/opentracing/opentracing-go"
	"golang.org/x/net/context"
)

func TestRefundIsIssued(t *testing.T) {
	result, err := NewAuthorisationService(100).Refund("6b28f29aca03a80007bbd1fb", 18, "")
	if err != nil {
		t.Fatalf("Refund: unexpected error %v", err)
	}
	if !result.Refunded || result.Amount != 18 || result.RefundID != "6b28f29aca03a80007bbd1fb" ||
		result.Currency != "USD" {
		t.Errorf("Refund: got %+v", result)
	}
}

func TestRefundIsPaidInTheOrdersCurrency(t *testing.T) {
	result, err := NewAuthorisationService(100).Refund("order-gbp", 14.22, "gbp")
	if err != nil || !result.Refunded || result.Currency != "GBP" || result.Message != "Refund of 14.22 GBP issued" {
		t.Errorf("GBP refund: got %+v, %v", result, err)
	}
	if _, err := NewAuthorisationService(100).Refund("order-jpy", 10, "JPY"); err != ErrInvalidRefund {
		t.Errorf("JPY refund: want ErrInvalidRefund, got %v", err)
	}
}

func TestSameRefundIdInAnotherCurrencyIsRefused(t *testing.T) {
	s := NewAuthorisationService(100)
	s.Refund("order-1", 18, "EUR")
	if _, err := s.Refund("order-1", 18, "GBP"); err != ErrRefundConflict {
		t.Errorf("same id, other currency: want ErrRefundConflict, got %v", err)
	}
}

func TestRefundIsNotLimitedLikeAuthorisation(t *testing.T) {
	// Authorisation declines over the limit; a refund of what was paid is never declined for its size.
	result, err := NewAuthorisationService(10).Refund("order-1", 89.99, "USD")
	if err != nil || !result.Refunded {
		t.Errorf("Refund over the authorisation limit: got %+v, %v", result, err)
	}
}

func TestRepeatedRefundIdIsPaidOnce(t *testing.T) {
	s := NewAuthorisationService(100).(*service)
	first, err1 := s.Refund("order-1", 16.2, "USD")
	second, err2 := s.Refund("order-1", 16.2, "")
	if err1 != nil || err2 != nil || !first.Refunded || !second.Refunded {
		t.Fatalf("Refund twice: got %+v/%v and %+v/%v", first, err1, second, err2)
	}
	if second.Message != "Refund already issued" {
		t.Errorf("second refund should report the earlier one, got %q", second.Message)
	}
	if len(s.refunds.paid) != 1 || s.refunds.paid["order-1"].cents != 1620 {
		t.Errorf("ledger should hold one refund of 1620 cents, has %v", s.refunds.paid)
	}
}

func TestSameRefundIdWithAnotherAmountIsRefused(t *testing.T) {
	s := NewAuthorisationService(100)
	s.Refund("order-1", 18, "USD")
	if _, err := s.Refund("order-1", 19, "USD"); err != ErrRefundConflict {
		t.Errorf("Refund with a different amount: want ErrRefundConflict, got %v", err)
	}
}

func TestInvalidRefundsAreRefused(t *testing.T) {
	s := NewAuthorisationService(100)
	for _, tc := range []struct {
		id     string
		amount float32
	}{
		{"", 10}, {"order-1", 0}, {"order-1", -5}, {"order-1", 0.001}, {"has space", 10},
		{"semi;colon", 10}, {strings.Repeat("a", 65), 10}, {"order-1", 2000000},
	} {
		if _, err := s.Refund(tc.id, tc.amount, "USD"); err != ErrInvalidRefund {
			t.Errorf("Refund(%q, %v): want ErrInvalidRefund, got %v", tc.id, tc.amount, err)
		}
	}
}

func postRefund(t *testing.T, url, body string) (int, map[string]interface{}) {
	res, err := http.Post(url+"/paymentRefund", "application/json", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal("ERROR", err)
	}
	defer res.Body.Close()
	var decoded map[string]interface{}
	json.NewDecoder(res.Body).Decode(&decoded)
	return res.StatusCode, decoded
}

func TestRefundOverHTTP(t *testing.T) {
	handler, _ := WireUp(context.Background(), float32(99.99), opentracing.GlobalTracer(), "test")
	ts := httptest.NewServer(handler)
	defer ts.Close()

	code, body := postRefund(t, ts.URL, `{"refundId":"6b28f29aca03a80007bbd1fb","amount":18.00}`)
	if code != http.StatusOK || body["refunded"] != true || body["amount"] != float64(18) {
		t.Errorf("refund: got %d %v", code, body)
	}
	code, body = postRefund(t, ts.URL, `{"refundId":"6b28f29aca03a80007bbd1fb","amount":18.00}`)
	if code != http.StatusOK || body["message"] != "Refund already issued" {
		t.Errorf("repeated refund: got %d %v", code, body)
	}
	if code, _ = postRefund(t, ts.URL, `{"refundId":"6b28f29aca03a80007bbd1fb","amount":5}`); code != http.StatusConflict {
		t.Errorf("same id, other amount: want 409, got %d", code)
	}
	if code, _ = postRefund(t, ts.URL, `{"refundId":"x","amount":0}`); code != http.StatusBadRequest {
		t.Errorf("zero amount: want 400, got %d", code)
	}
	if code, _ = postRefund(t, ts.URL, `not json`); code != http.StatusBadRequest {
		t.Errorf("bad JSON: want 400, got %d", code)
	}
	code, body = postRefund(t, ts.URL, `{"refundId":"order-eur","amount":16.56,"currency":"EUR"}`)
	if code != http.StatusOK || body["currency"] != "EUR" {
		t.Errorf("EUR refund: got %d %v", code, body)
	}
}

func TestAuthoriseInAnotherCurrencyOverHTTP(t *testing.T) {
	handler, _ := WireUp(context.Background(), float32(100), opentracing.GlobalTracer(), "test")
	ts := httptest.NewServer(handler)
	defer ts.Close()

	for _, tc := range []struct {
		body string
		want bool
	}{
		{`{"amount":7469.25,"currency":"INR","exchangeRate":83}`, true},
		{`{"amount":8713.34,"currency":"INR","exchangeRate":83}`, false},
		{`{"amount":99.99}`, true},
	} {
		res, err := http.Post(ts.URL+"/paymentAuth", "application/json", bytes.NewReader([]byte(tc.body)))
		if err != nil {
			t.Fatal("ERROR", err)
		}
		var auth Authorisation
		json.NewDecoder(res.Body).Decode(&auth)
		res.Body.Close()
		if auth.Authorised != tc.want {
			t.Errorf("%s: want authorised=%v, got %+v", tc.body, tc.want, auth)
		}
	}
}
