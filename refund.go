package payment

// refund.go: refunds for cancelled orders. Like authorisation this is a mock (no card network), but it keeps the
// one property a real refund must have: a refund id is paid at most once, so the caller can safely retry after a
// timeout. Paid refund ids are kept in memory (payment has no database); see README.

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sync"
)

// Refund is the outcome of a refund request.
type Refund struct {
	Refunded bool    `json:"refunded"`
	RefundID string  `json:"refundId"`
	Amount   float32 `json:"amount"`
	Currency string  `json:"currency"`
	Message  string  `json:"message"`
}

// ErrInvalidRefund: missing or malformed refund id, or an amount that is not above zero (HTTP 400).
var ErrInvalidRefund = errors.New("Invalid refund: needs a refundId and an amount above 0")

// ErrRefundConflict: this refund id was already paid with a different amount or currency (HTTP 409).
// Nothing is paid.
var ErrRefundConflict = errors.New("Refund id already used for a different amount or currency")

var refundIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// maxRefund bounds a single refund, well above anything the shop sells.
const maxRefund = 1000000

// paidRefund is what a refund id paid: an amount in cents of a currency.
type paidRefund struct {
	cents    int64
	currency string
}

// refundLedger remembers which refund ids were paid, and how much in which currency.
type refundLedger struct {
	mu   sync.Mutex
	paid map[string]paidRefund
}

func newRefundLedger() *refundLedger {
	return &refundLedger{paid: map[string]paidRefund{}}
}

func cents(amount float32) int64 {
	return int64(math.Floor(float64(amount)*100 + 0.5))
}

func (s *service) Refund(refundID string, amount float32, currency string) (Refund, error) {
	if !refundIDPattern.MatchString(refundID) || !(amount > 0) || amount > maxRefund {
		return Refund{}, ErrInvalidRefund
	}
	code, err := normaliseCurrency(currency)
	if err != nil {
		return Refund{}, ErrInvalidRefund
	}
	want := cents(amount)
	if want <= 0 {
		return Refund{}, ErrInvalidRefund
	}
	s.refunds.mu.Lock()
	defer s.refunds.mu.Unlock()
	if paid, ok := s.refunds.paid[refundID]; ok {
		if paid.cents != want || paid.currency != code {
			return Refund{}, ErrRefundConflict
		}
		// Already paid: report it again, pay nothing.
		return Refund{Refunded: true, RefundID: refundID, Amount: float32(paid.cents) / 100, Currency: code,
			Message: "Refund already issued"}, nil
	}
	s.refunds.paid[refundID] = paidRefund{cents: want, currency: code}
	return Refund{Refunded: true, RefundID: refundID, Amount: float32(want) / 100, Currency: code,
		Message: fmt.Sprintf("Refund of %.2f %s issued", float64(want)/100, code)}, nil
}
