package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/ai"
)

func (s server) workspaceModel(c *gin.Context, config *ai.WorkspaceModelConfig) (RequirementParser, bool) {
	if config == nil {
		return s.parser, true
	}
	return customWorkspaceModel(c, *config)
}

func customWorkspaceModel(c *gin.Context, config ai.WorkspaceModelConfig) (*ai.DeepSeek, bool) {
	if !secureWorkspaceModelRequest(c.Request) {
		respond(c, http.StatusForbidden, "custom_ai_requires_https", nil)
		return nil, false
	}
	provider, err := ai.NewCustomWorkspaceProvider(config)
	if err != nil {
		respond(c, http.StatusBadRequest, "invalid_custom_ai_config", nil)
		return nil, false
	}
	return provider, true
}

func secureWorkspaceModelRequest(request *http.Request) bool {
	if request.TLS != nil {
		return true
	}
	peer, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	// Behind the local reverse proxy, use the browser's Origin rather than a client-supplied forwarding header.
	origin, err := url.Parse(request.Header.Get("Origin"))
	if err != nil || origin.Host == "" || !strings.EqualFold(origin.Host, request.Host) {
		return false
	}
	host := origin.Hostname()
	return origin.Scheme == "https" || (origin.Scheme == "http" && (host == "localhost" || net.ParseIP(host).IsLoopback()))
}

func (s server) checkWorkspaceModel(c *gin.Context) {
	var input ai.WorkspaceModelConfig
	if !decode(c, &input) {
		return
	}
	provider, ok := customWorkspaceModel(c, input)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	err := provider.CheckWorkspaceConnection(ctx)
	workspaceModelResult(c, &input, gin.H{"connected": true}, err)
}

func workspaceModelResult(c *gin.Context, config *ai.WorkspaceModelConfig, result any, err error) {
	if config == nil || err == nil {
		aiWorkspaceResult(c, result, err)
		return
	}
	if errors.Is(err, ai.ErrUnavailable) {
		respond(c, http.StatusServiceUnavailable, "custom_ai_unavailable", nil)
		return
	}
	respond(c, http.StatusBadGateway, "custom_ai_response_error", nil)
}
