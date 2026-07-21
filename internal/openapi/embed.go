package openapi

import _ "embed"

//go:embed openapi.yaml
var Spec []byte

//go:embed swagger.html
var SwaggerHTML []byte
