package httpapi

import (
	"errors"

	"github.com/gofiber/fiber/v3"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
)

const keyHeader = "Idempotency-Key"

type createRequest struct {
	Prompt string `json:"prompt"`
}

type versionRequest struct {
	Version int64 `json:"version"`
}

type instructionRequest struct {
	Version     int64  `json:"version"`
	Instruction string `json:"instruction"`
}

type retryRequest struct {
	Run int `json:"run"`
}

func (s *server) routeCampaigns(api fiber.Router) {
	limits := s.aiLimits()
	ai := func(path string, handle fiber.Handler) { api.Post(path, limits[0], append(limits[1:], handle)...) }
	ai("/campaigns", s.create)
	api.Get("/campaigns", s.list)
	api.Get("/campaigns/:id", s.get)
	api.Get("/campaigns/:id/events", s.events)
	ai("/campaigns/:id/acknowledge-unsupported", s.acknowledge)
	ai("/campaigns/:id/audience/revise", s.reviseAudience)
	ai("/campaigns/:id/content/generate", s.generateTexts)
	ai("/campaigns/:id/content/:channel/revise", s.reviseText)
	ai("/campaigns/:id/generations/:generation/retry", s.retry)
}

// decode reads a JSON body. The library's error repeats parts of the body, so it is dropped.
func decode[T any](c fiber.Ctx) (T, error) {
	var body T
	if err := c.App().Config().JSONDecoder(c.Body(), &body); err != nil {
		return body, domain.ErrInvalidRequest
	}
	return body, nil
}

// target reads whose campaign a request is about. An ID that cannot exist is simply not found.
func target(c fiber.Ctx) (domain.OwnerID, domain.CampaignID, error) {
	visitor, isKnown := owner(c)
	id, err := domain.ParseCampaignID(c.Params("id"))
	if !isKnown || err != nil {
		return visitor, id, domain.ErrNotFound
	}
	return visitor, id, nil
}

// answer sends the state after the change, read again from the database.
func (s *server) answer(c fiber.Ctx, visitor domain.OwnerID, id domain.CampaignID) error {
	snapshot, err := s.Reader.Get(c.Context(), visitor, id)
	if err != nil {
		return err
	}
	return c.JSON(s.view(snapshot))
}

func (s *server) create(c fiber.Ctx) error {
	id, err := domain.ParseCampaignID(c.Get(keyHeader))
	if err != nil {
		return domain.ErrInvalidRequest
	}
	body, err := decode[createRequest](c)
	if err != nil {
		return err
	}
	visitor := ensureOwner(c)
	if err := s.Composer.CreateCampaign(c.Context(), visitor, id, body.Prompt); err != nil {
		return err
	}
	return s.answer(c, visitor, id)
}

func (s *server) list(c fiber.Ctx) error {
	visitor, isKnown := owner(c)
	if !isKnown {
		return c.JSON([]summaryResponse{})
	}
	list, err := s.Reader.List(c.Context(), visitor)
	if err != nil {
		return err
	}
	return c.JSON(summaries(list))
}

func (s *server) get(c fiber.Ctx) error {
	visitor, id, err := target(c)
	if err != nil {
		return err
	}
	return s.answer(c, visitor, id)
}

// aiRequest reads what every request that may start an AI call carries.
func aiRequest(c fiber.Ctx, version int64) (composer.Request, error) {
	visitor, id, err := target(c)
	if err != nil {
		return composer.Request{}, err
	}
	key, err := domain.ParseGenerationID(c.Get(keyHeader))
	if err != nil {
		return composer.Request{}, domain.ErrInvalidRequest
	}
	return composer.Request{Owner: visitor, Campaign: id, Key: key, Version: version}, nil
}

func (s *server) acknowledge(c fiber.Ctx) error {
	body, err := decode[versionRequest](c)
	if err != nil {
		return err
	}
	request, err := aiRequest(c, body.Version)
	if err != nil {
		return err
	}
	if err := s.Composer.Acknowledge(c.Context(), request); err != nil {
		return err
	}
	return s.answer(c, request.Owner, request.Campaign)
}

func (s *server) generateTexts(c fiber.Ctx) error {
	body, err := decode[versionRequest](c)
	if err != nil {
		return err
	}
	request, err := aiRequest(c, body.Version)
	if err != nil {
		return err
	}
	if err := s.Composer.GenerateTexts(c.Context(), request); err != nil {
		return err
	}
	return s.answer(c, request.Owner, request.Campaign)
}

func (s *server) reviseAudience(c fiber.Ctx) error {
	body, err := decode[instructionRequest](c)
	if err != nil {
		return err
	}
	request, err := aiRequest(c, body.Version)
	if err != nil {
		return err
	}
	if err := s.Composer.ReviseAudience(c.Context(), request, body.Instruction); err != nil {
		return err
	}
	return s.answer(c, request.Owner, request.Campaign)
}

func (s *server) reviseText(c fiber.Ctx) error {
	channel, channelErr := domain.ParseChannel(c.Params("channel"))
	body, bodyErr := decode[instructionRequest](c)
	if err := errors.Join(channelErr, bodyErr); err != nil {
		return err
	}
	request, err := aiRequest(c, body.Version)
	if err != nil {
		return err
	}
	if err := s.Composer.ReviseText(c.Context(), request, channel, body.Instruction); err != nil {
		return err
	}
	return s.answer(c, request.Owner, request.Campaign)
}

func (s *server) retry(c fiber.Ctx) error {
	visitor, id, err := target(c)
	if err != nil {
		return err
	}
	generation, err := domain.ParseGenerationID(c.Params("generation"))
	if err != nil {
		return domain.ErrNotFound
	}
	body, err := decode[retryRequest](c)
	if err != nil {
		return err
	}
	if err := s.Composer.Retry(c.Context(), visitor, id, generation, body.Run); err != nil {
		return err
	}
	return s.answer(c, visitor, id)
}
