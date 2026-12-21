// Package api makes the published HTTP contract available to the local adapter.
package api

import _ "embed"

//go:embed openapi.json
var OpenAPI string
