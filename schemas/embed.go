package schemas

import _ "embed"

// OpenAPI is the HTTP contract served by the API and used to generate the client.
//
//go:embed openapi.yaml
var OpenAPI []byte
