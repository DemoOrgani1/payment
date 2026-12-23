package payment

import (
	"github.com/go-kit/kit/log"
	"time"
)

// LoggingMiddleware logs method calls, parameters, results, and elapsed time.
func LoggingMiddleware(logger log.Logger) Middleware {
	return func(next Service) Service {
		return loggingMiddleware{
			next:   next,
			logger: logger,
		}
	}
}

type loggingMiddleware struct {
	next   Service
	logger log.Logger
}

func (mw loggingMiddleware) Authorise(amount float32, currency string, exchangeRate float32) (auth Authorisation, err error) {
	defer func(begin time.Time) {
		mw.logger.Log(
			"method", "Authorise",
			"amount", amount,
			"currency", currency,
			"result", auth.Authorised,
			"took", time.Since(begin),
		)
	}(time.Now())
	return mw.next.Authorise(amount, currency, exchangeRate)
}

func (mw loggingMiddleware) Refund(refundID string, amount float32, currency string) (refund Refund, err error) {
	defer func(begin time.Time) {
		mw.logger.Log(
			"method", "Refund",
			"refundId", refundID,
			"amount", amount,
			"currency", currency,
			"result", refund.Refunded,
			"message", refund.Message,
			"err", err,
			"took", time.Since(begin),
		)
	}(time.Now())
	return mw.next.Refund(refundID, amount, currency)
}

func (mw loggingMiddleware) Health() (health []Health) {
	defer func(begin time.Time) {
		mw.logger.Log(
			"method", "Health",
			"result", len(health),
			"took", time.Since(begin),
		)
	}(time.Now())
	return mw.next.Health()
}
