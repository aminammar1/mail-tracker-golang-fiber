package httpapi

import (
	"encoding/base64"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"

	"mailtruck/internal/repository"
	"mailtruck/internal/service"
)

var transparentGIF, _ = base64.StdEncoding.DecodeString("R0lGODlhAQABAPAAAAAAAAAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw==")

type Handler struct {
	tracker *service.TrackerService
}

func NewHandler(tracker *service.TrackerService) *Handler {
	return &Handler{tracker: tracker}
}

func (h *Handler) Health(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status": "ok",
	})
}

func (h *Handler) CreateMessage(c *fiber.Ctx) error {
	var input service.CreateMessageInput
	if err := c.BodyParser(&input); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	message, err := h.tracker.CreateMessage(input)
	if err != nil {
		status := fiber.StatusBadRequest
		if errors.Is(err, service.ErrGmailNotConfigured) {
			status = fiber.StatusPreconditionFailed
		}
		return fiber.NewError(status, err.Error())
	}

	return c.Status(fiber.StatusCreated).JSON(message)
}

func (h *Handler) ListMessages(c *fiber.Ctx) error {
	return c.JSON(h.tracker.ListMessages())
}

func (h *Handler) GetMessage(c *fiber.Ctx) error {
	message, err := h.tracker.GetMessage(c.Params("messageID"))
	if err != nil {
		if errors.Is(err, repository.ErrMessageNotFound) {
			return fiber.NewError(fiber.StatusNotFound, err.Error())
		}
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}

	return c.JSON(message)
}

func (h *Handler) GetRecipientHTML(c *fiber.Ctx) error {
	message, err := h.tracker.GetMessage(c.Params("messageID"))
	if err != nil {
		if errors.Is(err, repository.ErrMessageNotFound) {
			return fiber.NewError(fiber.StatusNotFound, err.Error())
		}
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}

	for _, recipient := range message.Recipients {
		if recipient.ID == c.Params("recipientID") {
			c.Type("html", "utf-8")
			return c.SendString(recipient.PersonalHTML)
		}
	}

	return fiber.NewError(fiber.StatusNotFound, "recipient not found")
}

func (h *Handler) SendDraft(c *fiber.Ctx) error {
	message, err := h.tracker.SendDraft(c.Params("messageID"))
	if err != nil {
		status := fiber.StatusInternalServerError
		switch {
		case errors.Is(err, repository.ErrMessageNotFound):
			status = fiber.StatusNotFound
		case errors.Is(err, service.ErrGmailNotConfigured):
			status = fiber.StatusPreconditionFailed
		}
		return fiber.NewError(status, err.Error())
	}

	return c.JSON(message)
}

func (h *Handler) TrackPixel(c *fiber.Ctx) error {
	_, _, err := h.tracker.TrackOpen(service.TrackOpenInput{
		MessageID:   c.Params("messageID"),
		RecipientID: trackingRecipientID(c),
		IPAddress:   resolveIPAddress(c),
		UserAgent:   c.Get(fiber.HeaderUserAgent),
		Country:     c.Get("CF-IPCountry"),
	})
	if err != nil && !errors.Is(err, repository.ErrMessageNotFound) {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}

	c.Set(fiber.HeaderContentType, "image/gif")
	c.Set(fiber.HeaderCacheControl, "no-store, no-cache, must-revalidate, max-age=0")
	c.Set("Pragma", "no-cache")
	c.Set("Expires", "0")
	c.Set("Surrogate-Control", "no-store")
	c.Set("Vary", "*")
	return c.Send(transparentGIF)
}

func trackingRecipientID(c *fiber.Ctx) string {
	if recipientID := strings.TrimSpace(c.Params("recipientID")); recipientID != "" {
		return recipientID
	}
	return strings.TrimSpace(c.Query("rid"))
}

func resolveIPAddress(c *fiber.Ctx) string {
	for _, header := range []string{"CF-Connecting-IP", "X-Forwarded-For", "X-Real-IP"} {
		value := strings.TrimSpace(c.Get(header))
		if value == "" {
			continue
		}
		if header == "X-Forwarded-For" {
			parts := strings.Split(value, ",")
			if len(parts) > 0 {
				return strings.TrimSpace(parts[0])
			}
		}
		return value
	}

	return c.IP()
}
