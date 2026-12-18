package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"control/internal/db"
)

const (
	updatesURL      = "https://releases.dummie.dev/api/v1/updates"
	updatesAppKey   = "dummie"
	updatesInterval = time.Hour
	updatesTimeout  = 5 * time.Second
)

type releaseDTO struct {
	Version   string `json:"version"`
	Date      string `json:"date"`
	URL       string `json:"url"`
	Changelog string `json:"changelog"`
}

type releasesResponse struct {
	Enabled        bool         `json:"enabled"`
	CurrentVersion string       `json:"current_version"`
	Update         *releaseDTO  `json:"update"`
	Releases       []releaseDTO `json:"releases"`
}

type updatesPayload struct {
	Update *struct {
		ReleaseVersion string `json:"release_version"`
		ReleaseDate    string `json:"release_date"`
		URL            string `json:"url"`
		Description    string `json:"description"`
	} `json:"update"`
	Releases []releaseDTO `json:"releases"`
}

type ReleasesHandler struct {
	q         *db.Queries
	client    *http.Client
	mu        sync.RWMutex
	cached    *updatesPayload
	fetchedAt time.Time
}

func newReleasesHandler(q *db.Queries) *ReleasesHandler {
	return &ReleasesHandler{q: q, client: &http.Client{Timeout: updatesTimeout}}
}

// buildVersion is the running version as the releases server and the console see it:
// v-prefixed, so a dev build stamped 0.0.63-dev reads v0.0.63-dev.
func buildVersion() string {
	if version == "" || version == "dev" {
		return "dev"
	}
	return "v" + strings.TrimPrefix(version, "v")
}

func (h *ReleasesHandler) enabled(ctx context.Context) bool {
	return boolSetting(ctx, h.q, settingUpdateCheckEnabled)
}

// Run checks for updates now and then every hour; a failed check keeps the last good answer.
func (h *ReleasesHandler) Run(ctx context.Context) {
	ticker := time.NewTicker(updatesInterval)
	defer ticker.Stop()
	for {
		h.refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// settingChanged refreshes right away when checks are switched on over a stale cache.
func (h *ReleasesHandler) settingChanged(enabled bool) {
	if !enabled {
		return
	}
	h.mu.RLock()
	stale := h.cached == nil || time.Since(h.fetchedAt) >= updatesInterval
	h.mu.RUnlock()
	if stale {
		go h.refresh(context.Background())
	}
}

func (h *ReleasesHandler) refresh(ctx context.Context) {
	if !h.enabled(ctx) {
		return
	}
	payload, err := h.fetch(ctx)
	if err != nil {
		var se statusError
		if errors.As(err, &se) && se == http.StatusNotFound {
			log.Printf("releases: %s returned 404, check the app key and domain", updatesURL)
		}
		return
	}
	h.mu.Lock()
	h.cached = payload
	h.fetchedAt = time.Now()
	h.mu.Unlock()
}

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("status %d", int(e)) }

func (h *ReleasesHandler) fetch(ctx context.Context) (*updatesPayload, error) {
	ctx, cancel := context.WithTimeout(ctx, updatesTimeout)
	defer cancel()

	v := buildVersion()
	q := url.Values{"key": {updatesAppKey}, "v": {v}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, updatesURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "dummie/"+v)

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode)
	}

	var payload updatesPayload
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

// @Summary     Release notes and whether an update is out
// @Description Served from the control server's hourly check. Any failure reads as no update; with checks turned off by an admin, enabled is false and the list is empty.
// @Tags        releases
// @Produce     json
// @Security    BearerAuth
// @Success     200 {object} releasesResponse
// @Failure     401 {object} apiError
// @Router      /releases [get]
func (h *ReleasesHandler) List(c *echo.Context) error {
	current := buildVersion()
	if !h.enabled(c.Request().Context()) {
		return c.JSON(http.StatusOK, releasesResponse{CurrentVersion: current, Releases: []releaseDTO{}})
	}
	h.mu.RLock()
	cached := h.cached
	h.mu.RUnlock()
	return c.JSON(http.StatusOK, buildReleasesResponse(current, cached))
}

func buildReleasesResponse(current string, p *updatesPayload) releasesResponse {
	res := releasesResponse{Enabled: true, CurrentVersion: current, Releases: []releaseDTO{}}
	if p == nil || len(p.Releases) == 0 {
		return res
	}

	if p.Update != nil && !isDevVersion(current) {
		if cmp, ok := compareVersions(p.Update.ReleaseVersion, current); ok && cmp > 0 {
			res.Update = &releaseDTO{
				Version:   p.Update.ReleaseVersion,
				Date:      p.Update.ReleaseDate,
				URL:       p.Update.URL,
				Changelog: p.Update.Description,
			}
			for _, r := range p.Releases {
				if cmp, ok := compareVersions(r.Version, current); ok && cmp > 0 {
					res.Releases = append(res.Releases, r)
				}
			}
			return res
		}
	}

	res.Releases = append(res.Releases, p.Releases[0])
	return res
}

func isDevVersion(v string) bool {
	return v == "dev" || strings.HasSuffix(v, "-dev")
}

type semver struct {
	core [3]int
	pre  []string
}

func parseSemver(s string) (semver, bool) {
	var v semver
	s, _, _ = strings.Cut(strings.TrimPrefix(strings.TrimSpace(s), "v"), "+")
	core, pre, hasPre := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.core[i] = n
	}
	if hasPre {
		v.pre = strings.Split(pre, ".")
	}
	return v, true
}

// compareVersions orders two semver strings; ok is false when either does not parse.
func compareVersions(a, b string) (int, bool) {
	va, okA := parseSemver(a)
	vb, okB := parseSemver(b)
	if !okA || !okB {
		return 0, false
	}
	for i := range va.core {
		if va.core[i] != vb.core[i] {
			return sign(va.core[i] - vb.core[i]), true
		}
	}
	switch {
	case len(va.pre) == 0 && len(vb.pre) == 0:
		return 0, true
	case len(va.pre) == 0:
		return 1, true
	case len(vb.pre) == 0:
		return -1, true
	}
	for i := 0; i < len(va.pre) && i < len(vb.pre); i++ {
		if c := comparePreIdent(va.pre[i], vb.pre[i]); c != 0 {
			return c, true
		}
	}
	return sign(len(va.pre) - len(vb.pre)), true
}

func comparePreIdent(a, b string) int {
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil:
		return sign(na - nb)
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}
