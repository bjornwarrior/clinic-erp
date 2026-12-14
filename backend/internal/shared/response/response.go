package response

import "github.com/labstack/echo/v4"

type Envelope struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
	Error   interface{} `json:"error,omitempty"`
	Meta    interface{} `json:"meta,omitempty"`
}

type PaginationMeta struct {
	Page       int         `json:"page"`
	Limit      int         `json:"limit"`
	TotalItems int64       `json:"total_items"`
	TotalPages int         `json:"total_pages"`
	Summary    interface{} `json:"summary,omitempty"`
}

func JSON(c echo.Context, status int, message string, data interface{}) error {
	return c.JSON(status, Envelope{
		Success: status >= 200 && status < 300,
		Message: message,
		Data:    data,
	})
}

func JSONWithMeta(c echo.Context, status int, message string, data interface{}, meta interface{}) error {
	return c.JSON(status, Envelope{
		Success: status >= 200 && status < 300,
		Message: message,
		Data:    data,
		Meta:    meta,
	})
}

func Error(c echo.Context, status int, message string, errDetail interface{}) error {
	return c.JSON(status, Envelope{
		Success: false,
		Message: message,
		Error:   errDetail,
	})
}

func ErrorWithData(c echo.Context, status int, message string, data interface{}, errDetail interface{}) error {
	return c.JSON(status, Envelope{
		Success: false,
		Message: message,
		Data:    data,
		Error:   errDetail,
	})
}
