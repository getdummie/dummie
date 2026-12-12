package agent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

// mcpServerName is pi's name for the fleet's info server; its tools show up
// as mcp__dummie__<tool>.
const mcpServerName = "dummie"

type piMCPServer struct {
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
}

// refreshInfoMCP points pi at the read-only info server, and drops the entry
// when it cannot be reached so pi is not left retrying a dead server.
func refreshInfoMCP(tld string) error {
	path := filepath.Join(piDir(), "mcp.json")
	base, err := findInfo(tld)
	if err != nil {
		_ = writeEntries(path, "mcpServers", map[string]any{mcpServerName: nil})
		return err
	}
	return writeEntries(path, "mcpServers", map[string]any{mcpServerName: piMCPServer{
		URL:         base + "/mcp",
		Description: "Read-only details about this VM and its owner's account",
	}})
}

type piMCPStdio struct {
	Command     string   `json:"command"`
	Args        []string `json:"args"`
	Description string   `json:"description,omitempty"`
}

// refreshBrowserMCP points pi at this binary's browser bridge; pi takes MCP
// servers only from its config file.
func refreshBrowserMCP() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return writeEntries(filepath.Join(piDir(), "mcp.json"), "mcpServers", map[string]any{browserServerName: piMCPStdio{
		Command:     self,
		Args:        []string{"agent", "browser-mcp"},
		Description: "The user's own web browser, through the dummie extension",
	}})
}

// findInfo prefers https and falls back to http, as fetchModels does.
func findInfo(tld string) (string, error) {
	var errs []error
	for _, scheme := range []string{"https", "http"} {
		base := fmt.Sprintf("%s://info.int.%s", scheme, tld)
		if err := probe(base + "/"); err != nil {
			errs = append(errs, err)
			continue
		}
		return base, nil
	}
	return "", errors.Join(errs...)
}

func probe(url string) error {
	ctx, cancel := context.WithTimeout(context.Background(), modelsTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	return nil
}
