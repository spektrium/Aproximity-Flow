// This file keeps the frontend tree out of `go test ./...`.
// Node packages sometimes ship .go files, and the Go toolchain would otherwise
// try to build them as part of the server module.
module aproximity.dev/flow/web

go 1.27.5
