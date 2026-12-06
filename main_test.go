package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// sample is the API response for 2023-01-01.
var sample = WordleAPIData{ID: 2191, Solution: "whine", PrintDate: "2023-01-01", DaysSinceLaunch: 561, Editor: "Tracy Bennett"}

// withTestServer points [wordleAPIBaseURL] at a test server that runs handler, until the test ends.
func withTestServer(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	upstream := httptest.NewServer(handler)
	t.Cleanup(upstream.Close)
	original := wordleAPIBaseURL
	wordleAPIBaseURL = upstream.URL
	t.Cleanup(func() { wordleAPIBaseURL = original })
}

// callTool calls [getWordleData] with args and fails the test on a JSON-RPC error.
func callTool(t *testing.T, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	req := mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "get_wordle_solution", Arguments: args}}
	result, err := getWordleData(t.Context(), req)
	if err != nil {
		t.Fatalf("args %v: got JSON-RPC error %v, want a tool result", args, err)
	}
	return result
}

// TestServer_EndToEnd drives [newServer] over stdio pipes, as an MCP client does.
func TestServer_EndToEnd(t *testing.T) {
	withTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/2023-01-01.json" {
			t.Errorf("upstream path = %s, want /2023-01-01.json", r.URL.Path)
		}
		json.NewEncoder(w).Encode(sample)
	})

	// Step 1: Start the server on in-memory stdin and stdout.
	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	go server.NewStdioServer(newServer()).Listen(t.Context(), stdinR, stdoutW)
	t.Cleanup(func() { stdinW.Close() })
	lines := bufio.NewScanner(stdoutR)

	// call sends a JSON-RPC request with params (raw JSON), and decodes its result into out.
	id := 0
	call := func(method, params string, out any) {
		t.Helper()
		id++
		fmt.Fprintf(stdinW, `{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`+"\n", id, method, params)
		if !lines.Scan() {
			t.Fatalf("%s: no response: %v", method, lines.Err())
		}
		var resp struct {
			Result json.RawMessage
			Error  *struct{ Message string }
		}
		if err := json.Unmarshal(lines.Bytes(), &resp); err != nil || resp.Error != nil {
			t.Fatalf("%s: bad response %s (%v)", method, lines.Bytes(), err)
		}
		if err := json.Unmarshal(resp.Result, out); err != nil {
			t.Fatalf("%s: decode result: %v", method, err)
		}
	}

	// Step 2: Do the handshake, and check the server name and version.
	var initResult struct {
		ServerInfo struct{ Name, Version string }
	}
	call("initialize", `{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1"}}`, &initResult)
	if got := initResult.ServerInfo; got.Name != "Wordle MCP" || got.Version != version {
		t.Errorf("serverInfo = %+v, want Wordle MCP %s", got, version)
	}
	fmt.Fprintln(stdinW, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)

	// Step 3: Check that the tool is listed with a required date.
	var listResult struct {
		Tools []struct {
			Name        string
			InputSchema struct{ Required []string }
		}
	}
	call("tools/list", `{}`, &listResult)
	if tools := listResult.Tools; len(tools) != 1 || tools[0].Name != "get_wordle_solution" || !slices.Equal(tools[0].InputSchema.Required, []string{"date"}) {
		t.Errorf("tools = %+v, want get_wordle_solution with required [date]", tools)
	}

	// Step 4: Call the tool, and check the structured content.
	var callResult struct {
		IsError           bool
		StructuredContent WordleAPIData
	}
	call("tools/call", `{"name":"get_wordle_solution","arguments":{"date":"2023-01-01"}}`, &callResult)
	if callResult.IsError || callResult.StructuredContent != sample {
		t.Errorf("tools/call = %+v, want %+v", callResult, sample)
	}
}

// TestGetWordleData_BadInput checks that a missing or bad date is a tool error, and the API is not called.
func TestGetWordleData_BadInput(t *testing.T) {
	withTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("upstream called for bad input: %s", r.URL.Path)
	})

	cases := []map[string]any{{}}
	for _, date := range []string{"", "2023/01/01", "2023-1-1", "2023-02-30", "Jan 1 2023", "../../x", "2023-01-01?x=1"} {
		cases = append(cases, map[string]any{"date": date})
	}
	for _, args := range cases {
		if result := callTool(t, args); !result.IsError {
			t.Errorf("args %v: want a tool error", args)
		}
	}
}

// TestGetWordleData_UpstreamFailure checks that each upstream failure becomes a tool error.
func TestGetWordleData_UpstreamFailure(t *testing.T) {
	original := httpClient
	httpClient = &http.Client{Timeout: 100 * time.Millisecond}
	t.Cleanup(func() { httpClient = original })

	cases := map[string]http.HandlerFunc{
		// The NYT API sends this JSON body with a 404. It decodes into an empty WordleAPIData.
		"not found": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"status":"ERROR","errors":["Not Found"],"results":[]}`))
		},
		"not json": func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("not json")) },
		"stalled": func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			json.NewEncoder(w).Encode(sample)
		},
	}
	for name, handler := range cases {
		t.Run(name, func(t *testing.T) {
			withTestServer(t, handler)
			if result := callTool(t, map[string]any{"date": "2023-01-01"}); !result.IsError {
				t.Errorf("want a tool error, got %+v", result)
			}
		})
	}
}
