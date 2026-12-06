# AGENTS.md

An MCP server in Go with one tool, `get_wordle_solution`. It reads JSON-RPC on stdin, writes JSON-RPC on stdout, and gets each solution from the NYT Wordle API.

## Layout

- `main.go`: the MCP server (`newServer`) and the tool handler (`getWordleData`).
- `wordle.go`: the NYT API client (`fetchWordleData`).
- `main_test.go`: an end-to-end stdio test and the handler tests. No Go test calls the real API.
- `.github/workflows/test.yml`: vet, gofmt, text rules, tests, and a Docker smoke test against the real API.
- `.github/workflows/publish-image.yml`: publishes the image for `vX.Y.Z` tags only.

## Commands

```sh
go vet ./... && go test ./...
docker build -t mcp-wordle-go:ci .
```

## Rules

CI checks gofmt, stdout prints (`fmt.Print*`), em dashes and emoji. Do not repeat those checks here; fix the code.

These rules need judgment:

- Check input at the tool boundary, before it goes into the API URL.
- Return bad input and upstream failures as tool errors (`mcp.NewToolResultError`), not as Go errors.
- A new regression test must fail when its fix is reverted. Use the real upstream response shape in fakes.
- A smoke test that pipes requests to the server must keep stdin open until the reply arrives. mcp-go cancels running calls when stdin closes.
- Update dependencies with the Go CLI (`go get -u ./...`, then `go mod tidy`). Do not edit `go.mod` or `go.sum` by hand.
- Do not add UPX back. It saved 0.9 MB of pull size but added 0.19 s to every session start.
- Write godoc on each function in 1 or 2 lines, with `[Name]` doc links. Label the flow of longer functions with `// Step N:` or `// Step N.M:`.
- Write commits as Conventional Commits, one concern each.

## Release

Push a tag `vX.Y.Z`. The publish workflow runs the tests, then pushes `:vX.Y.Z` and `:latest`. The tag becomes the MCP server version.
