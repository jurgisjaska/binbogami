package templates

import "embed"

//go:embed *.html
var FS embed.FS

//go:embed logo.png
var Logo []byte
