package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"
)

// browserServerName is what every harness calls the bridge; tools show up as
// e.g. mcp__dummie_browser__page.
const browserServerName = "dummie_browser"

// browserTimeout covers an action waiting on the user's approval in the panel.
const browserTimeout = 10 * time.Minute

type browserTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

var tabProp = map[string]any{"type": "integer", "description": "Tab id from the tabs tool; the active tab when left out"}

// browserTools run in the user's own browser through the dummie extension,
// signed in as the user, so actions wait for their approval.
var browserTools = []browserTool{
	{"tabs", "List the tabs open in the user's browser: id, title, url, and which is active.", schema(map[string]any{})},
	{"page", "Read a tab: url, title, the user's selection, and the visible text of the page. Long pages come in parts; pass offset to read on.", schema(map[string]any{
		"tab_id":    tabProp,
		"offset":    map[string]any{"type": "integer", "description": "Character offset into the page text"},
		"max_chars": map[string]any{"type": "integer", "description": "Characters to return, at most 100000 (default 40000)"},
	})},
	{"html", "Save a tab's HTML (or one element's, by CSS selector) as a file in this VM and return its path, to grep or parse.", schema(map[string]any{
		"tab_id":   tabProp,
		"selector": map[string]any{"type": "string", "description": "CSS selector of the element to save; the whole document when left out"},
	})},
	{"screenshot", "Capture what is visible in a tab as an image. A tab_id that is not active is brought to the front first.", schema(map[string]any{"tab_id": tabProp})},
	{"query", "Find elements in a tab by CSS selector: tag, text, and attributes like href, name, value and aria-label. Use it to pick selectors for click and type.", schema(map[string]any{
		"selector": map[string]any{"type": "string"},
		"tab_id":   tabProp,
		"limit":    map[string]any{"type": "integer", "description": "Most elements to return (default 50)"},
	}, "selector")},
	{"navigate", "Open a url in a tab, or in a new tab, and wait for it to load. Needs the user's approval.", schema(map[string]any{
		"url":     map[string]any{"type": "string"},
		"tab_id":  tabProp,
		"new_tab": map[string]any{"type": "boolean"},
	}, "url")},
	{"click", "Click the first element matching a CSS selector. Needs the user's approval.", schema(map[string]any{
		"selector": map[string]any{"type": "string"},
		"tab_id":   tabProp,
	}, "selector")},
	{"type", "Type text into the first input matching a CSS selector, replacing its value, and optionally submit its form. Needs the user's approval.", schema(map[string]any{
		"selector": map[string]any{"type": "string"},
		"text":     map[string]any{"type": "string"},
		"submit":   map[string]any{"type": "boolean"},
		"tab_id":   tabProp,
	}, "selector", "text")},
	{"scroll", "Scroll a tab to an element by CSS selector, or by a number of pixels.", schema(map[string]any{
		"selector": map[string]any{"type": "string"},
		"dy":       map[string]any{"type": "integer", "description": "Pixels to scroll down; negative scrolls up"},
		"tab_id":   tabProp,
	})},
}

type browserReply struct {
	Content json.RawMessage `json:"content"`
	IsError bool            `json:"is_error"`
}

type browserCalls struct {
	mu      sync.Mutex
	seq     int
	pending map[string]chan browserReply
	// last is the browser that last prompted, so the agent works in the
	// browser it was asked from.
	last *client
}

func (b *browserCalls) use(c *client) {
	b.mu.Lock()
	b.last = c
	b.mu.Unlock()
}

func (b *browserCalls) forget(c *client) {
	b.mu.Lock()
	if b.last == c {
		b.last = nil
	}
	b.mu.Unlock()
}

// target is the browser that last prompted, else any browser still attached.
func (d *daemon) browserTarget() *client {
	d.browser.mu.Lock()
	last := d.browser.last
	d.browser.mu.Unlock()
	if last != nil {
		return last
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for c := range d.clients {
		if c.isBrowser() {
			return c
		}
	}
	return nil
}

func (d *daemon) callBrowser(tool string, args json.RawMessage) (browserReply, error) {
	target := d.browserTarget()
	if target == nil {
		return browserReply{}, errors.New("no browser is attached: the user has to open the dummie extension's panel on this vm")
	}
	b := &d.browser
	b.mu.Lock()
	b.seq++
	id := "b" + strconv.Itoa(b.seq)
	ch := make(chan browserReply, 1)
	if b.pending == nil {
		b.pending = map[string]chan browserReply{}
	}
	b.pending[id] = ch
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
	}()

	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	target.send(map[string]any{"t": "browser_call", "call": id, "tool": tool, "args": args})
	select {
	case r := <-ch:
		return r, nil
	case <-target.gone:
		return browserReply{}, errors.New("the browser detached before it answered")
	case <-time.After(browserTimeout):
		return browserReply{}, fmt.Errorf("the browser did not answer within %s", browserTimeout)
	}
}

func (d *daemon) finishBrowserCall(id string, r browserReply) {
	d.browser.mu.Lock()
	ch := d.browser.pending[id]
	d.browser.mu.Unlock()
	if ch != nil {
		select {
		case ch <- r:
		default:
		}
	}
}

// browserCall is the bridge asking on the agent's behalf.
func (c *client) browserCall(r request) {
	reply, err := c.d.callBrowser(r.Tool, r.Args)
	if err != nil {
		text, _ := json.Marshal([]map[string]string{{"type": "text", "text": err.Error()}})
		reply = browserReply{Content: text, IsError: true}
	}
	c.send(map[string]any{"t": "browser_result", "req": r.Req, "content": reply.Content, "is_error": reply.IsError})
}

// browserMCPCommand is how a harness starts the bridge to this daemon.
func (d *daemon) browserMCPCommand() (string, []string) {
	self, err := os.Executable()
	if err != nil {
		self = "dinit"
	}
	return self, []string{"agent", "browser-mcp", "--sock", d.sock}
}
