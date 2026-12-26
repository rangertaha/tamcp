// Package tools is the plugin registry for MCP tools. Each tool subpackage
// registers itself via init() and is wired onto the MCP server at agent
// startup.
package tools

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/config"
	"gorm.io/gorm"
)

// Context is the runtime passed to a plugin when it is attached to the MCP
// server. Plugins add their tools via mcp.AddTool(ctx.Server, ...).
type Context struct {
	Server *mcp.Server
	Config *config.Config
	DB     *gorm.DB
}

// Plugin is the interface every tool plugin implements.
type Plugin interface {
	Name() string
	Attach(ctx *Context) error
}

var (
	registryMu sync.Mutex
	registry   = map[string]Plugin{}
)

// Register adds p to the plugin registry. Call from the plugin's init().
func Register(p Plugin) {
	registryMu.Lock()
	defer registryMu.Unlock()
	name := p.Name()
	if _, dup := registry[name]; dup {
		panic(fmt.Sprintf("tools: duplicate plugin %q", name))
	}
	registry[name] = p
}

// Names returns the names of all registered plugins, sorted.
func Names() []string {
	registryMu.Lock()
	defer registryMu.Unlock()
	out := make([]string, 0, len(registry))
	for n := range registry {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// AttachAll attaches every enabled plugin to the MCP server.
//
// A plugin is enabled if a matching `tool "name" { enabled = true }` or
// `provider "name" { enabled = true }` block is present in the config, or if
// no matching block is declared (default-on).
func AttachAll(ctx *Context) error {
	registryMu.Lock()
	defer registryMu.Unlock()

	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		if !pluginEnabled(ctx.Config, name) {
			continue
		}
		if err := registry[name].Attach(ctx); err != nil {
			return fmt.Errorf("attach %q: %w", name, err)
		}
	}
	return nil
}

// Closer is a plugin that has something to finish when the server ends.
type Closer interface{ Close() }

// CloseAll closes the plugins that are Closers.
func CloseAll() {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, p := range registry {
		if c, ok := p.(Closer); ok {
			c.Close()
		}
	}
}

func pluginEnabled(cfg *config.Config, name string) bool {
	if cfg == nil {
		return true
	}
	// Polymarket and Kalshi are a provider and a broker, so the names of the
	// brokers end with _broker. A broker is off until the config turns it on.
	if broker, ok := strings.CutSuffix(name, "_broker"); ok {
		b := cfg.GetBroker(broker)
		return b != nil && b.Enabled
	}
	if t := cfg.GetTool(name); t != nil {
		return t.Enabled
	}
	if p := cfg.GetProvider(name); p != nil {
		return p.Enabled
	}
	return true
}
