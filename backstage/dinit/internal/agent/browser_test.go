package agent

import (
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func serveTestDaemon(t *testing.T) *daemon {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "agent.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	d := &daemon{sock: sock, home: t.TempDir(), clients: map[*client]struct{}{}, procs: map[string]proc{}, watches: map[string]*watch{}}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go d.serveClient(c)
		}
	}()
	return d
}

func sendJSON(t *testing.T, c net.Conn, v any) {
	t.Helper()
	b, _ := json.Marshal(v)
	if err := WriteFrame(c, OpText, b); err != nil {
		t.Fatal(err)
	}
}

// readUntil skips frames until one of type typ arrives.
func readUntil(t *testing.T, c net.Conn, typ string) map[string]any {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, payload, err := ReadFrame(c)
		if err != nil {
			t.Fatalf("waiting for %s: %v", typ, err)
		}
		var m map[string]any
		if json.Unmarshal(payload, &m) == nil && m["t"] == typ {
			return m
		}
	}
}

func TestBrowserCallReachesTheBrowserAndBack(t *testing.T) {
	d := serveTestDaemon(t)
	tab, err := net.Dial("unix", d.sock)
	if err != nil {
		t.Fatal(err)
	}
	defer tab.Close()
	sendJSON(t, tab, map[string]any{"t": "hello", "browser": true})
	if h := readUntil(t, tab, "hello"); h["browser_tools"] != true {
		t.Fatalf("hello does not offer browser tools: %v", h)
	}

	done := make(chan browserReply, 1)
	go func() {
		r, err := askDaemon(d.sock, "m1", "page", json.RawMessage(`{"max_chars":10}`))
		if err != nil {
			r = browserReply{IsError: true, Content: json.RawMessage(`"` + err.Error() + `"`)}
		}
		done <- r
	}()

	call := readUntil(t, tab, "browser_call")
	if call["tool"] != "page" || call["args"].(map[string]any)["max_chars"] != float64(10) {
		t.Fatalf("unexpected call %v", call)
	}
	sendJSON(t, tab, map[string]any{"t": "browser_result", "call": call["call"], "content": []map[string]string{{"type": "text", "text": "hi"}}})

	select {
	case r := <-done:
		if r.IsError || !strings.Contains(string(r.Content), `"hi"`) {
			t.Fatalf("got %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the bridge never got its answer")
	}
}

func TestBrowserCallWithNoBrowserFails(t *testing.T) {
	d := serveTestDaemon(t)
	r, err := askDaemon(d.sock, "m1", "tabs", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !r.IsError || !strings.Contains(string(r.Content), "no browser is attached") {
		t.Fatalf("got %+v", r)
	}
}

func TestBridgeIsSkippedByBroadcasts(t *testing.T) {
	d := serveTestDaemon(t)
	bridge, err := net.Dial("unix", d.sock)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	sendJSON(t, bridge, map[string]any{"t": "browser_call", "req": "m1", "tool": "tabs"})
	readUntil(t, bridge, "browser_result")

	d.broadcast(map[string]any{"t": "sessions"})
	_ = bridge.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, _, err := ReadFrame(bridge); err == nil {
		t.Fatal("a broadcast reached the bridge")
	}
	if !d.idle() {
		t.Fatal("a waiting bridge kept the daemon from idling")
	}
}
