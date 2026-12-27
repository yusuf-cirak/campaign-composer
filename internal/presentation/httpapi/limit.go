package httpapi

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

// clientIPHeader is written by our own nginx, which overwrites whatever the visitor sent. Nothing else
// can reach this process, and X-Forwarded-For is never read.
const clientIPHeader = "X-Real-IP"

// aiLimits guard the requests that may start an AI call. The address comes first: identities are free,
// so a visitor who drops the cookie is held by it.
// shortcut: counted in this process, move to a shared store when api runs more than once.
func (s *server) aiLimits() []any {
	limit := func(most int, key func(fiber.Ctx) string) fiber.Handler {
		return limiter.New(limiter.Config{
			Max: most, Expiration: time.Minute, LimiterMiddleware: limiter.SlidingWindow{}, KeyGenerator: key,
			LimitReached: func(fiber.Ctx) error { return fiber.ErrTooManyRequests },
		})
	}
	return []any{
		limit(s.IPLimit, func(c fiber.Ctx) string {
			if ip := c.Get(clientIPHeader); ip != "" {
				return ip
			}
			return c.IP()
		}),
		limit(s.OwnerLimit, func(c fiber.Ctx) string {
			if id, ok := owner(c); ok {
				return id.String()
			}
			return "new " + c.Get(keyHeader) // without an identity only the address counts
		}),
	}
}
