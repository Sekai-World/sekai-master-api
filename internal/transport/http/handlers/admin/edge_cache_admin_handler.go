package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/edgepurge"
	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/response"
)

const (
	// edgeCachePurgeTimeout bounds a manual purge, retries and rate-limit
	// waits included.
	edgeCachePurgeTimeout = 45 * time.Second
	// maxEdgeCachePurgeBodyBytes and maxEdgeCachePurgeRegions bound the
	// request.
	maxEdgeCachePurgeBodyBytes = 4 << 10
	maxEdgeCachePurgeRegions   = 32
)

// EdgeCachePurger purges the edge cache by tag (edgepurge.Purger).
type EdgeCachePurger interface {
	PurgeRegions(ctx context.Context, regions []string) ([]string, error)
}

type EdgeCacheAdminHandler struct {
	purger EdgeCachePurger
}

type edgeCachePurgeRequest struct {
	// Regions to purge; empty purges every answer of this API (master-data).
	Regions []string `json:"regions" example:"jp"`
}

// NewEdgeCacheAdminHandler returns the handler; a nil purger answers 503.
func NewEdgeCacheAdminHandler(purger EdgeCachePurger) *EdgeCacheAdminHandler {
	return &EdgeCacheAdminHandler{purger: purger}
}

// Purge godoc
// @Summary Purge the Cloudflare edge cache by tag
// @Description Purges region-<region> and region-all for the given regions, or master-data (every answer of this API) without regions, plus EDGE_CACHE_PURGE_EXTRA_TAGS.
// @Tags admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param payload body edgeCachePurgeRequest false "Optional regions to purge"
// @Success 200 {object} shared.EdgeCachePurgeResponse
// @Failure 400 {object} shared.ErrorResponse
// @Failure 401 {object} shared.ErrorResponse
// @Failure 403 {object} shared.ErrorResponse
// @Failure 502 {object} shared.ErrorResponse
// @Failure 503 {object} shared.ErrorResponse
// @Router /admin/master-data/edge-cache/purge [post]
func (handler *EdgeCacheAdminHandler) Purge(c *gin.Context) {
	if handler == nil || handler.purger == nil {
		response.Error(c, http.StatusServiceUnavailable, "EDGE_CACHE_PURGE_DISABLED", "edge cache purge is not configured")
		return
	}

	// The body is read rather than judged by Content-Length, so an empty
	// chunked body also means "no regions".
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxEdgeCachePurgeBodyBytes))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid edge cache purge request payload")
		return
	}
	request := edgeCachePurgeRequest{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &request); err != nil {
			response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid edge cache purge request payload")
			return
		}
	}
	if len(request.Regions) > maxEdgeCachePurgeRegions {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "too many regions in the edge cache purge request")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), edgeCachePurgeTimeout)
	defer cancel()
	tags, err := handler.purger.PurgeRegions(ctx, request.Regions)
	switch {
	case err == nil:
		response.JSON(c, http.StatusOK, shared.EdgeCachePurgeResponse{Status: "ok", Tags: tags})
	case errors.Is(err, edgepurge.ErrNotConfigured):
		response.Error(c, http.StatusServiceUnavailable, "EDGE_CACHE_PURGE_DISABLED", "edge cache purge is not configured")
	case errors.Is(err, edgepurge.ErrUnknownRegion):
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
	default:
		response.Error(c, http.StatusBadGateway, "EDGE_CACHE_PURGE_FAILED", "edge cache purge failed: "+err.Error())
	}
}
