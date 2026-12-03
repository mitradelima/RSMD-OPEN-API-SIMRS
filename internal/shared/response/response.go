package response

import "github.com/gofiber/fiber/v2"

type Response struct {
	Status  string `json:"status"`
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

func Success(c *fiber.Ctx, message string, data any, code ...int) error {
	statusCode := 200
	if len(code) > 0 {
		statusCode = code[0]
	}
	return c.Status(statusCode).JSON(Response{
		Status:  "success",
		Code:    statusCode,
		Message: message,
		Data:    data,
	})
}

func Error(c *fiber.Ctx, code int, message string) error {
	return c.Status(code).JSON(Response{
		Status:  "error",
		Code:    code,
		Message: message,
		Data:    nil,
	})
}
