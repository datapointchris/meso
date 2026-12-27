// Package tools holds no code. Its go.mod pins each tool that runs as
// `go -C tools tool <tool>`, so a tool's requirements stay out of the API's and
// the CLI's build graphs. The package exists because `go vet ./...` refuses a
// module with no package.
package tools
