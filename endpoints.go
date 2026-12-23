package payment

import (
	"github.com/go-kit/kit/endpoint"
	"github.com/go-kit/kit/tracing/opentracing"
	stdopentracing "github.com/opentracing/opentracing-go"
	"golang.org/x/net/context"
)

// Endpoints collects the endpoints that comprise the Service.
type Endpoints struct {
	AuthoriseEndpoint endpoint.Endpoint
	RefundEndpoint    endpoint.Endpoint
	HealthEndpoint    endpoint.Endpoint
}

// MakeEndpoints returns an Endpoints structure, where each endpoint is
// backed by the given service.
func MakeEndpoints(s Service, tracer stdopentracing.Tracer) Endpoints {
	return Endpoints{
		AuthoriseEndpoint: opentracing.TraceServer(tracer, "POST /paymentAuth")(MakeAuthoriseEndpoint(s)),
		RefundEndpoint:    opentracing.TraceServer(tracer, "POST /paymentRefund")(MakeRefundEndpoint(s)),
		HealthEndpoint:    opentracing.TraceServer(tracer, "GET /health")(MakeHealthEndpoint(s)),
	}
}

// MakeListEndpoint returns an endpoint via the given service.
func MakeAuthoriseEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (response interface{}, err error) {
		var span stdopentracing.Span
		span, ctx = stdopentracing.StartSpanFromContext(ctx, "authorize payment")
		span.SetTag("service", "payment")
		defer span.Finish()
		req := request.(AuthoriseRequest)
		authorisation, err := s.Authorise(req.Amount, req.Currency, req.ExchangeRate)
		return AuthoriseResponse{Authorisation: authorisation, Err: err}, nil
	}
}

// MakeRefundEndpoint returns an endpoint that refunds a cancelled order.
func MakeRefundEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (response interface{}, err error) {
		var span stdopentracing.Span
		span, ctx = stdopentracing.StartSpanFromContext(ctx, "refund payment")
		span.SetTag("service", "payment")
		defer span.Finish()
		req := request.(RefundRequest)
		refund, err := s.Refund(req.RefundID, req.Amount, req.Currency)
		return RefundResponse{Refund: refund, Err: err}, nil
	}
}

// RefundRequest asks for Amount to be paid back under RefundID (the caller's order id).
type RefundRequest struct {
	RefundID string  `json:"refundId"`
	Amount   float32 `json:"amount"`
	Currency string  `json:"currency"` // the order's currency; USD when empty
}

// RefundResponse carries the Refund, or Err.
type RefundResponse struct {
	Refund Refund
	Err    error
}

// MakeHealthEndpoint returns current health of the given service.
func MakeHealthEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (response interface{}, err error) {
		var span stdopentracing.Span
		span, ctx = stdopentracing.StartSpanFromContext(ctx, "health check")
		span.SetTag("service", "payment")
		defer span.Finish()
		health := s.Health()
		return healthResponse{Health: health}, nil
	}
}

// AuthoriseRequest represents a request for payment authorisation.
// The Amount is the total amount of the transaction
type AuthoriseRequest struct {
	Amount float32 `json:"amount"`
	// Currency of Amount (USD when empty) and units of it per US dollar.
	Currency     string  `json:"currency"`
	ExchangeRate float32 `json:"exchangeRate"`
}

// AuthoriseResponse returns a response of type Authorisation and an error, Err.
type AuthoriseResponse struct {
	Authorisation Authorisation
	Err           error
}

type healthRequest struct {
	//
}

type healthResponse struct {
	Health []Health `json:"health"`
}
