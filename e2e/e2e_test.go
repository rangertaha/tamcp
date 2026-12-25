//go:build e2e

// Package e2e builds tamcp, starts its server and calls the tools over stdio,
// like an MCP client does. Run it with make e2e.
package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var binary, root string

func TestMain(m *testing.M) {
	os.Exit(func() int {
		dir, err := os.MkdirTemp("", "tamcp-e2e")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(dir)
		if root, err = filepath.Abs(".."); err != nil {
			panic(err)
		}
		binary = filepath.Join(dir, "tamcp")
		args := []string{"build", "-o", binary}
		if os.Getenv("GOCOVERDIR") != "" {
			args = append(args, "-cover", "-coverpkg=github.com/rangertaha/tamcp/...")
		}
		build := exec.Command("go", append(args, "./cmd/tamcp")...)
		build.Dir, build.Stderr = root, os.Stderr
		if err := build.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "build:", err)
			return 1
		}
		return m.Run()
	}())
}

const plots = `
tool "plots" {
  enabled    = true
  output_dir = "plots"
  auto_open  = false
}
`

// prices is the config of the CSV provider with the example prices.
func prices() string {
	return fmt.Sprintf("provider \"csv\" {\n enabled = true\n prices_path = %q\n}\n", filepath.Join(root, "examples", "prices.csv"))
}

// command runs tamcp in dir, without the config of the user.
func command(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "XDG_CONFIG_HOME=" + dir, "PATH=" + os.Getenv("PATH")}
	if d := os.Getenv("GOCOVERDIR"); d != "" {
		cmd.Env = append(cmd.Env, "GOCOVERDIR="+d)
	}
	return cmd
}

type server struct {
	*mcp.ClientSession
	dir string
}

// start runs the server with a config, and stops it when the test ends. Tools
// without a block in the config are on, so the ones that make requests are off
// unless the config has them.
func start(t *testing.T, config string) *server {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"massive", "polymarket", "kalshi"} {
		if !strings.Contains(config, fmt.Sprintf("provider %q", name)) {
			config += fmt.Sprintf("provider %q {\n enabled = false\n}\n", name)
		}
	}
	config = "datadir = \"data\"\nlogging {\n level = \"error\"\n}\ndatabase {\n driver = \"sqlite\"\n dsn = \"tamcp.db\"\n}\n" + config
	if err := os.WriteFile(filepath.Join(dir, "config.hcl"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := command(dir, "--config", "config.hcl", "server")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect: %v\n%s", err, stderr.String())
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("server: %v\n%s", err, stderr.String())
		}
	})
	return &server{session, dir}
}

func (s *server) call(t *testing.T, tool string, args any) *mcp.CallToolResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if c, ok := c.(*mcp.TextContent); ok {
			b.WriteString(c.Text)
		}
	}
	return b.String()
}

// ok calls a tool that has to work, and reads its structured answer into out.
func (s *server) ok(t *testing.T, tool string, args, out any) *mcp.CallToolResult {
	t.Helper()
	res := s.call(t, tool, args)
	if res.IsError {
		t.Fatalf("%s: %s", tool, text(res))
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatalf("%s: %v in %.300s", tool, err, b)
	}
	return res
}

// fails calls a tool that has to answer with an error that has all of want.
func (s *server) fails(t *testing.T, tool string, args any, want ...string) {
	t.Helper()
	res := s.call(t, tool, args)
	got := text(res)
	if !res.IsError {
		t.Errorf("%s %v worked: %.200s", tool, args, got)
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s %v: %q isn't in the error %q", tool, args, w, got)
		}
	}
}
