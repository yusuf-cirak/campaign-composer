package httpapi

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/provider"
	"smart-campaign-composer/internal/obs"
)

// webhook takes results from the provider. nginx does not pass this path on.
func (s *server) webhook(c fiber.Ctx) error {
	if _, err := domain.ParseChannel(c.Params("channel")); err != nil {
		return fiber.ErrNotFound
	}
	body := c.Body()
	err := provider.CheckSignature(s.WebhookSecret, c.Get(provider.TimestampHeader), c.Get(provider.SignatureHeader), body, time.Now())
	if err != nil {
		obs.Count(c.Context(), obs.Webhooks, 1, "outcome", "bad_signature")
		return fiber.ErrForbidden
	}
	events, broken, err := provider.ParseWebhook(body)
	if errors.Is(err, provider.ErrBadWebhook) {
		obs.Count(c.Context(), obs.Webhooks, 1, "outcome", "bad_body")
		return fiber.ErrBadRequest
	}
	if err != nil {
		return err
	}
	if err := s.Inbox.StoreWebhookEvents(c.Context(), events, broken); err != nil {
		return err
	}
	obs.Count(c.Context(), obs.Webhooks, 1, "outcome", "accepted")
	return c.SendStatus(fiber.StatusOK)
}
