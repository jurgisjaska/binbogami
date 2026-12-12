package openapi

import (
	"embed"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"
)

//go:embed *.yaml
var Files embed.FS

// Spec identifies an embedded service OpenAPI specification file.
type Spec string

const (
	// CommonSpec is the shared OpenAPI components document referenced by service specs.
	CommonSpec = "common.yaml"

	// Auth is the OpenAPI specification for the Auth service.
	Auth Spec = "auth.yaml"

	// Receipt is the OpenAPI specification for the Receipt service.
	Receipt Spec = "receipt.yaml"

	// User is the OpenAPI specification for the User service.
	User Spec = "user.yaml"

	// ContentTypeYAML is the media type used when serving OpenAPI YAML specifications.
	ContentTypeYAML = "application/yaml; charset=utf-8"
)

// Register mounts GET /openapi.yaml for the given service specification and
// GET /common.yaml so relative $ref links to ./common.yaml resolve over HTTP.
func Register(e *echo.Echo, spec Spec) error {
	specBytes, err := Files.ReadFile(string(spec))
	if err != nil {
		return fmt.Errorf("read openapi spec %q: %w", spec, err)
	}

	commonBytes, err := Files.ReadFile(CommonSpec)
	if err != nil {
		return fmt.Errorf("read common openapi spec: %w", err)
	}

	e.GET("/openapi.yaml", func(c *echo.Context) error {
		return c.Blob(http.StatusOK, ContentTypeYAML, specBytes)
	})
	e.GET("/common.yaml", func(c *echo.Context) error {
		return c.Blob(http.StatusOK, ContentTypeYAML, commonBytes)
	})

	return nil
}
