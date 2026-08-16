package server

import (
	"embed"

	"github.com/gofiber/fiber/v3"
)

//go:embed all:docs
var docsFS embed.FS

func registerDocs(app *fiber.App) {
	app.Get("/api/docs/openapi.yaml", func(c fiber.Ctx) error {
		data, err := docsFS.ReadFile("docs/openapi.yaml")
		if err != nil {
			return fiber.NewError(fiber.StatusNotFound, "文档不存在")
		}
		c.Set("Content-Type", "application/yaml")
		return c.Send(data)
	})
	app.Get("/api/docs/openapi-v2.yaml", func(c fiber.Ctx) error {
		data, err := docsFS.ReadFile("docs/openapi-v2.yaml")
		if err != nil {
			return fiber.NewError(fiber.StatusNotFound, "文档不存在")
		}
		c.Set("Content-Type", "application/yaml")
		return c.Send(data)
	})
}
