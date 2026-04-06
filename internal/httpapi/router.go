package httpapi

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"mailtruck/internal/service"
)

func NewRouter(tracker *service.TrackerService) *fiber.App {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Use(recover.New())

	handler := NewHandler(tracker)

	app.Get("/health", handler.Health)
	app.Get("/t/:messageID/pixel.gif", handler.TrackPixel)
	app.Get("/t/:messageID/r/:recipientID/pixel.gif", handler.TrackPixel)

	api := app.Group("/api")
	api.Get("/messages", handler.ListMessages)
	api.Get("/messages/:messageID", handler.GetMessage)
	api.Get("/messages/:messageID/recipients/:recipientID/html", handler.GetRecipientHTML)
	api.Post("/messages", handler.CreateMessage)
	api.Post("/messages/:messageID/send", handler.SendDraft)

	return app
}
