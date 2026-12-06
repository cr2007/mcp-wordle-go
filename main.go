// Mcp-wordle-go is an MCP server that returns the Wordle solution for a date.
//
// It speaks JSON-RPC on stdin and stdout, and gets each solution from the NYT Wordle API.
package main

import (
	"context"
	"log"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// version is set at build time with -ldflags "-X main.version=vX.Y.Z".
var version = "dev"

// main serves [newServer] on stdin and stdout until the client closes stdin.
// Logs go to stderr, because stdout carries the JSON-RPC stream.
func main() {
	if err := server.ServeStdio(newServer()); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// newServer returns the MCP server with the get_wordle_solution tool, served by [getWordleData].
func newServer() *server.MCPServer {
	s := server.NewMCPServer("Wordle MCP", version, server.WithToolCapabilities(false))
	s.AddTool(mcp.NewTool("get_wordle_solution",
		mcp.WithDescription("Returns the Wordle solution for a date from 2021-05-19 to 23 days in the future."),
		mcp.WithString("date", mcp.Required(), mcp.Description("Date in YYYY-MM-DD format")),
	), getWordleData)
	return s
}

// getWordleData handles a get_wordle_solution call and returns the [WordleAPIData] as JSON.
// Bad input and upstream failures become tool errors (isError), not JSON-RPC errors.
func getWordleData(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// Step 1: Check the date argument.
	// Step 1.1: Read it.
	date, err := request.RequireString("date")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	// Step 1.2: Accept only a real YYYY-MM-DD date, because the date goes into the URL path.
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return mcp.NewToolResultError("date must be a valid date in YYYY-MM-DD format"), nil
	}

	// Step 2: Fetch the solution.
	data, err := fetchWordleData(ctx, date)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to fetch wordle solution", err), nil
	}

	// Step 3: Return it as text and structured content. Marshal cannot fail for this struct.
	return mcp.NewToolResultJSON(data)
}
