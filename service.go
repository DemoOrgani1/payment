package payment

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Middleware decorates a service.
type Middleware func(Service) Service

type Service interface {
	// Authorise an amount in a currency; exchangeRate is units of that currency per US dollar (ignored for USD).
	Authorise(amount float32, currency string, exchangeRate float32) (Authorisation, error) // POST /paymentAuth
	Refund(refundID string, amount float32, currency string) (Refund, error)               // POST /paymentRefund
	Health() []Health                                                                       // GET /health
}

type Authorisation struct {
	Authorised bool   `json:"authorised"`
	Message    string `json:"message"`
}

type Health struct {
	Service string `json:"service"`
	Status  string `json:"status"`
	Time    string `json:"time"`
}

// NewFixedService returns a simple implementation of the Service interface,
// fixed over a predefined set of socks and tags. In a real service you'd
// probably construct this with a database handle to your socks DB, etc.
func NewAuthorisationService(declineOverAmount float32) Service {
	return &service{
		declineOverAmount: declineOverAmount,
		refunds:           newRefundLedger(),
	}
}

type service struct {
	declineOverAmount float32
	refunds           *refundLedger
}

func (s *service) Authorise(amount float32, currency string, exchangeRate float32) (Authorisation, error) {
	if amount == 0 {
		return Authorisation{}, ErrInvalidPaymentAmount
	}
	if amount < 0 {
		return Authorisation{}, ErrInvalidPaymentAmount
	}
	code, err := normaliseCurrency(currency)
	if err != nil {
		return Authorisation{}, err
	}
	// The decline limit is in US dollars: an amount in another currency is compared at the order's rate, so the
	// same basket is accepted or declined in every currency.
	usd := float64(amount)
	if code != "USD" {
		if !(exchangeRate > 0) {
			return Authorisation{}, ErrInvalidCurrency
		}
		usd = float64(amount) / float64(exchangeRate)
	}
	authorised := false
	message := "Payment declined"
	if usd <= float64(s.declineOverAmount)+0.000001 {
		authorised = true
		message = "Payment authorised"
	} else if code == "USD" {
		message = fmt.Sprintf("Payment declined: amount exceeds %.2f", s.declineOverAmount)
	} else {
		message = fmt.Sprintf("Payment declined: amount %.2f %s exceeds %.2f USD", amount, code, s.declineOverAmount)
	}
	return Authorisation{
		Authorised: authorised,
		Message:    message,
	}, nil
}

func (s *service) Health() []Health {
	var health []Health
	app := Health{"payment", "OK", time.Now().String()}
	health = append(health, app)
	return health
}

var ErrInvalidPaymentAmount = errors.New("Invalid payment amount")

// ErrInvalidCurrency: a currency other than USD, EUR, GBP or INR, or a non-USD amount without its exchange rate.
var ErrInvalidCurrency = errors.New("Invalid currency: use USD, EUR, GBP or INR with its exchange rate")

var currencies = map[string]bool{"USD": true, "EUR": true, "GBP": true, "INR": true}

// normaliseCurrency: "" means USD (callers from before currencies); otherwise one of the shop's currencies.
func normaliseCurrency(code string) (string, error) {
	upper := strings.ToUpper(strings.TrimSpace(code))
	if upper == "" {
		return "USD", nil
	}
	if !currencies[upper] {
		return "", ErrInvalidCurrency
	}
	return upper, nil
}
