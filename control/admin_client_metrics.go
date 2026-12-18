package main

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"control/internal/proto"
)

const metricsJobWait = 5 * time.Second

// GetClientMetrics asks a connected host for a fresh reading, for the admin
// page's live view; the stored 30s report stays on the client itself.
func (h *AdminHandler) GetClientMetrics(c *echo.Context) error {
	ctx := c.Request().Context()
	id := c.Param("id")
	if _, err := parseUUID(id); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid client id")
	}
	if !h.hub.Connected(id) {
		return echo.NewHTTPError(http.StatusConflict, "this host is not connected")
	}

	res, err := h.hub.Ask(ctx, id, proto.Job{Kind: proto.KindHostMetrics}, metricsJobWait)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadGateway, "the host did not report its metrics")
	}
	if !res.OK || res.Metrics == nil {
		msg := res.Error
		if msg == "" {
			msg = "the host could not read its metrics"
		}
		return echo.NewHTTPError(http.StatusBadGateway, msg)
	}
	m := res.Metrics
	return c.JSON(http.StatusOK, clientMetricsDTO{
		ReportedAt:     time.Now().UTC().Format(time.RFC3339),
		CPUCount:       int32(m.CPUCount),
		CPUPercent:     m.CPUPercent,
		Load1:          m.Load1,
		Load5:          m.Load5,
		Load15:         m.Load15,
		MemTotalBytes:  m.MemTotalBytes,
		MemUsedBytes:   m.MemUsedBytes,
		DiskTotalBytes: m.DiskTotalBytes,
		DiskUsedBytes:  m.DiskUsedBytes,
		UptimeSeconds:  m.UptimeSeconds,
	})
}
