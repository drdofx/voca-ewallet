package httpapi

import (
	"encoding/json"

	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	"github.com/gofiber/fiber/v3"
)

func writeStored(c fiber.Ctx, response application.StoredResponse) error {
	c.Status(response.Status)
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
	if response.Replayed {
		c.Set("Idempotent-Replayed", "true")
	}
	var body map[string]any
	if json.Unmarshal(response.Body, &body) == nil {
		if data, ok := body["data"].(map[string]any); ok {
			if operationID, ok := data["operation_id"].(string); ok {
				c.Locals("operation_id", operationID)
			}
		}
		if errorBody, ok := body["error"].(map[string]any); ok {
			if code, ok := errorBody["code"].(string); ok {
				c.Locals("error_code", code)
			}
		}
		if response.Status >= 400 {
			body["request_id"] = requestIDFrom(c)
			return c.JSON(body)
		}
	}
	return c.Send(response.Body)
}

func writeData(c fiber.Ctx, status int, data any) error {
	return c.Status(status).JSON(fiber.Map{"data": data})
}

func writeError(c fiber.Ctx, status int, code, message string) error {
	c.Locals("error_code", code)
	requestID, _ := c.Locals("request_id").(string)
	return c.Status(status).JSON(fiber.Map{
		"error":      fiber.Map{"code": code, "message": message},
		"request_id": requestID,
	})
}
