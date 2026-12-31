package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vincentsch/sitechorus-cli/internal/fakesite"
)

// serveMCP runs `sitechorus mcp serve` with args in process and connects a
// client to its standard input and output.
func serveMCP(t *testing.T, e env, args ...string) *sdk.ClientSession {
	t.Helper()
	dir := t.TempDir()
	app := testApp()
	app.Factory().LookupEnv = func(k string) (string, bool) { v, ok := e[k]; return v, ok }
	app.Factory().UserConfigDir = func() (string, error) { return dir, nil }
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var stderr bytes.Buffer
	done := make(chan int)
	go func() {
		code := app.RunIO(append([]string{"mcp", "serve"}, args...), inR, outW, &stderr)
		outW.Close()
		done <- code
	}()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(), &sdk.IOTransport{Reader: outR, Writer: inW}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		inW.Close()
		if code := <-done; code != 0 {
			t.Errorf("mcp serve exited %d: %s", code, stderr.String())
		}
	})
	return cs
}

func TestMCPServe(t *testing.T) {
	srv := fakesite.Start(t, fakesite.Options{})

	t.Run("lists the tools without a login and runs them with one", func(t *testing.T) {
		cs := serveMCP(t, loggedIn(srv.URL))
		list, err := cs.ListTools(context.Background(), nil)
		if err != nil || len(list.Tools) != 21 {
			t.Fatalf("tools: %v %d", err, len(list.Tools))
		}
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "sitechorus_get_status"})
		if err != nil || res.IsError {
			t.Fatalf("status: %v %v", err, res)
		}
		var status map[string]any
		if err := json.Unmarshal([]byte(res.Content[0].(*sdk.TextContent).Text), &status); err != nil || status["coverage_available"] != true {
			t.Fatalf("status: %v %s", err, res.Content[0].(*sdk.TextContent).Text)
		}
	})

	t.Run("--site is the default site of every tool", func(t *testing.T) {
		cs := serveMCP(t, nil, "--site", "shop")
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "sitechorus_list_editions"})
		if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*sdk.TextContent).Text, "shop") {
			t.Fatalf("got %v %v", err, res)
		}
	})
}

func TestMCPServeHelpShowsTheSetup(t *testing.T) {
	res := run(t, nil, "mcp", "serve", "--help")
	for _, line := range []string{"claude mcp add sitechorus -- sitechorus mcp serve", "codex mcp add sitechorus -- sitechorus mcp serve", "[mcp_servers.sitechorus]"} {
		if !strings.Contains(res.Stdout, line) {
			t.Errorf("help lacks %q:\n%s", line, res.Stdout)
		}
	}
}
