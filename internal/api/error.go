package api

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
)

// CustomHTTPErrorHandler handles errors in an HTTP request and returns a JSON response with appropriate status and message.
func CustomHTTPErrorHandler(c *echo.Context, err error) {
	if resp, uErr := echo.UnwrapResponse(c.Response()); uErr == nil {
		if resp.Committed {
			return
		}
	}

	code := http.StatusInternalServerError
	message := http.StatusText(http.StatusInternalServerError)

	if he, ok := errors.AsType[*echo.HTTPError](err); ok {
		code = he.Code
		if he.Message != "" {
			message = he.Message
		} else {
			message = http.StatusText(he.Code)
		}
	} else if sc := echo.StatusCode(err); sc != 0 {
		code = sc
		message = http.StatusText(code)
	}

	if c.Request().Method == http.MethodHead {
		_ = c.NoContent(code)
		return
	}

	c.Response().Header().Set("Content-Type", "application/json")
	_ = c.JSON(code, Error(message))
}
