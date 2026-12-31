// Package notes exports embedded build-time specifications for runtime inspection.
package notes

import _ "embed"

// OpenAPIJSON is the compiler-generated OpenAPI 3.1.0 specification.
//
//go:embed openapi.json
var OpenAPIJSON []byte
