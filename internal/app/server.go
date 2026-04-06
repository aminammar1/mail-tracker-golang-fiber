package app

import (
	"github.com/gofiber/fiber/v2"

	"mailtruck/internal/config"
	"mailtruck/internal/httpapi"
	"mailtruck/internal/service"
)

func NewHTTPServer(_ config.Config, tracker *service.TrackerService) *fiber.App {
	return httpapi.NewRouter(tracker)
}
