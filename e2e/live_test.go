//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type live struct {
	Running bool
	Where   string
	Status  struct {
		Feeds []struct {
			Feed      string
			Connected bool
			Buffered  int `json:"rows_buffered"`
			Written   int `json:"rows_written"`
		}
	}
	Available []struct{ Name string } `json:"available_feeds"`
}

// The live feeds write what they got when they are stopped, when the client
// goes away, and when the program is ended.
func TestLive(t *testing.T) {
	t.Parallel()
	minute := time.Now().UTC().Truncate(time.Minute)
	ws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			_, b, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var m struct{ Action, Params string }
			json.Unmarshal(b, &m)
			say := `[{"ev":"status","status":"success","message":"subscribed to: ` + m.Params + `"}]`
			if m.Action == "auth" {
				say = `[{"ev":"status","status":"auth_success","message":"authenticated"}]`
			}
			c.Write(r.Context(), websocket.MessageText, []byte(say))
			if m.Action == "subscribe" {
				c.Write(r.Context(), websocket.MessageText, fmt.Appendf(nil, `[{"ev":"XA","pair":"BTC-USD","o":1,"c":2,"h":3,"l":1,"v":5,"s":%d}]`, minute.UnixMilli()))
			}
		}
	}))
	defer ws.Close()
	config := func(dir string) string {
		return fmt.Sprintf("tool \"lake\" {\n enabled = true\n dir = %q\n live {\n  url = %q\n  feeds = [\"crypto_minute\"]\n }\n}\n"+
			"provider \"massive\" {\n enabled = false\n rest {\n  apikey = \"key\"\n }\n}\n", theirs(dir), "ws"+strings.TrimPrefix(ws.URL, "http"))
	}
	count := func(s *server, want int) {
		t.Helper()
		var out table
		s.ok(t, "query", map[string]any{"sql": fmt.Sprintf("SELECT count(*), min(close) FROM crypto_minute WHERE date = DATE '%s'", minute.Format("2006-01-02"))}, &out)
		if got := fmt.Sprint(out.Result.Rows); got != fmt.Sprintf("[[%d 2]]", want) {
			t.Errorf("the table has %s, want %d", got, want)
		}
	}
	buffered := func(s *server) {
		t.Helper()
		for range 100 {
			var out live
			if s.ok(t, "live_status", map[string]any{}, &out); out.Running && out.Status.Feeds[0].Buffered == 1 {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("no rows came")
	}

	dir := filepath.Join(t.TempDir(), "lake")
	a, b := start(t, config(dir)), start(t, config(dir))
	var out live
	if a.ok(t, "live_status", map[string]any{}, &out); out.Running || len(out.Available) != 5 {
		t.Errorf("%+v", out)
	}
	if a.ok(t, "live_start", map[string]any{}, &out); !out.Running || out.Where != "this server" || !out.Status.Feeds[0].Connected {
		t.Fatalf("%+v", out)
	}
	buffered(a)
	if b.ok(t, "live_status", map[string]any{}, &out); !out.Running || out.Where != "another program" {
		t.Errorf("%+v", out)
	}
	for _, tool := range []string{"live_start", "live_stop"} {
		if res := b.call(t, tool, map[string]any{}); !res.IsError || !strings.Contains(text(res), "another program") {
			t.Errorf("%s: %s", tool, text(res))
		}
	}
	if res := a.call(t, "live_start", map[string]any{"feeds": []string{"indices_values"}}); !res.IsError {
		t.Error("the feeds started twice")
	}
	if a.ok(t, "live_stop", map[string]any{}, &out); out.Running || out.Status.Feeds[0].Written != 1 {
		t.Errorf("%+v", out)
	}
	count(b, 1)
	if res := a.call(t, "live_start", map[string]any{"feeds": []string{"indices_values"}}); !res.IsError || !strings.Contains(text(res), "allow_tick_data") {
		t.Error(text(res))
	}

	a.ok(t, "live_start", map[string]any{}, &out)
	buffered(a)
	a.Close()
	count(b, 2)

	if strings.HasSuffix(run[len(run)-1], ".exe") {
		return // Windows has no signals
	}
	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, "c.hcl"), []byte("logging {}\n"+config(dir)), 0o600); err != nil {
		t.Fatal(err)
	}
	for i, args := range [][]string{{"live"}, {"live", "--feed", "crypto_minute"}} {
		cmd := command(work, append([]string{"--config", "c.hcl"}, args...)...)
		var log strings.Builder
		cmd.Stderr = &log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill() })
		buffered(b)
		cmd.Process.Signal([]os.Signal{os.Interrupt, syscall.SIGTERM}[i])
		if err := cmd.Wait(); err != nil || !strings.Contains(log.String(), "wrote 1 rows") {
			t.Errorf("tamcp %v: %v\n%s", args, err, log.String())
		}
		count(b, 3+i)
	}

	// a server that is ended writes its rows too
	cmd := command(work, "--config", "c.hcl", "server")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill() })
	fmt.Fprintln(in, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`)
	fmt.Fprintln(in, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	fmt.Fprintln(in, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"live_start","arguments":{}}}`)
	buffered(b)
	cmd.Process.Signal(syscall.SIGTERM)
	if err := cmd.Wait(); err != nil {
		t.Error(err)
	}
	count(b, 5)
}
