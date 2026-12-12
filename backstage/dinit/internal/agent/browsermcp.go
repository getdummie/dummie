package agent

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const mcpProtocol = "2025-06-18"

type mcpMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// BrowserMCP serves the browser tools to a harness over stdio, passing each
// call to the agent daemon, which asks the attached browser.
func BrowserMCP(version string, args []string) int {
	sock := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--sock" && i+1 < len(args) {
			sock = args[i+1]
			i++
		}
	}
	if sock == "" {
		dir, err := stateDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		sock = socketPath(dir, binaryID(version))
	}

	var outMu sync.Mutex
	out := json.NewEncoder(os.Stdout)
	write := func(v any) {
		outMu.Lock()
		defer outMu.Unlock()
		_ = out.Encode(v)
	}
	reply := func(id json.RawMessage, result any) {
		write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
	fail := func(id json.RawMessage, code int, msg string) {
		write(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}})
	}

	var seq atomic.Int64
	in := bufio.NewReaderSize(os.Stdin, 1<<20)
	for {
		line, err := in.ReadBytes('\n')
		if len(line) > 0 {
			var m mcpMessage
			if json.Unmarshal(line, &m) != nil {
				fail(json.RawMessage("null"), -32700, "parse error")
			} else if len(m.ID) > 0 && m.Method != "" {
				switch m.Method {
				case "initialize":
					var p struct {
						ProtocolVersion string `json:"protocolVersion"`
					}
					_ = json.Unmarshal(m.Params, &p)
					if p.ProtocolVersion == "" {
						p.ProtocolVersion = mcpProtocol
					}
					reply(m.ID, map[string]any{
						"protocolVersion": p.ProtocolVersion,
						"capabilities":    map[string]any{"tools": map[string]any{}},
						"serverInfo":      map[string]any{"name": "dummie-browser", "version": version},
						"instructions":    "Tools that act in the user's own web browser, where they are signed in. Use them when the user refers to what they are looking at.",
					})
				case "ping":
					reply(m.ID, map[string]any{})
				case "tools/list":
					reply(m.ID, map[string]any{"tools": browserTools})
				case "tools/call":
					go func(m mcpMessage) {
						var p struct {
							Name      string          `json:"name"`
							Arguments json.RawMessage `json:"arguments"`
						}
						if err := json.Unmarshal(m.Params, &p); err != nil || p.Name == "" {
							fail(m.ID, -32602, "tools/call needs a name")
							return
						}
						res, err := askDaemon(sock, "m"+strconv.FormatInt(seq.Add(1), 10), p.Name, p.Arguments)
						if err != nil {
							reply(m.ID, map[string]any{"content": []map[string]string{{"type": "text", "text": err.Error()}}, "isError": true})
							return
						}
						content := res.Content
						if len(content) == 0 || string(content) == "null" {
							content = json.RawMessage("[]")
						}
						reply(m.ID, map[string]any{"content": content, "isError": res.IsError})
					}(m)
				default:
					fail(m.ID, -32601, "method not found: "+m.Method)
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0
			}
			return 1
		}
	}
}

// askDaemon opens a connection per call; the daemon's broadcasts on it are
// skipped while waiting for the answer.
func askDaemon(sock, req, tool string, args json.RawMessage) (browserReply, error) {
	conn, err := net.Dial("unix", sock)
	if err != nil {
		return browserReply{}, fmt.Errorf("the agent daemon is not running: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(browserTimeout + time.Minute))
	b, _ := json.Marshal(map[string]any{"t": "browser_call", "req": req, "tool": tool, "args": args})
	if err := WriteFrame(conn, OpText, b); err != nil {
		return browserReply{}, err
	}
	for {
		_, payload, err := ReadFrame(conn)
		if err != nil {
			return browserReply{}, err
		}
		var m struct {
			T       string          `json:"t"`
			Req     string          `json:"req"`
			Message string          `json:"message"`
			Content json.RawMessage `json:"content"`
			IsError bool            `json:"is_error"`
		}
		if json.Unmarshal(payload, &m) != nil || m.Req != req {
			continue
		}
		switch m.T {
		case "browser_result":
			return browserReply{Content: m.Content, IsError: m.IsError}, nil
		case "error":
			return browserReply{}, errors.New(m.Message)
		}
	}
}
