package ai

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// WorkspaceModelConfig is a request-scoped, user-selected text model.
type WorkspaceModelConfig struct {
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	APIKey   string `json:"api_key"`
}

var (
	ErrCustomWorkspaceConfig = errors.New("invalid custom workspace model configuration")
	customDialer             = &net.Dialer{Timeout: 5 * time.Second}
	customModelName          = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,159}$`)
	customModelHost          = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,251}[A-Za-z0-9]$`)
	customWorkspaceTransport = &http.Transport{
		DialContext:            dialCustomWorkspaceEndpoint,
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    8 * time.Second,
		ResponseHeaderTimeout:  20 * time.Second,
		IdleConnTimeout:        30 * time.Second,
		MaxIdleConns:           32,
		MaxResponseHeaderBytes: 64 << 10,
	}
)

func NewCustomWorkspaceProvider(config WorkspaceModelConfig) (*DeepSeek, error) {
	endpoint, err := customWorkspaceEndpoint(config.Endpoint)
	model, key := strings.TrimSpace(config.Model), strings.TrimSpace(config.APIKey)
	if err != nil || !customModelName.MatchString(model) || !validCustomAPIKey(key) {
		return nil, ErrCustomWorkspaceConfig
	}

	provider := NewProvider(endpoint, key, model)
	provider.models = []string{model}
	provider.omitResponseFormat = true
	provider.omitThinking = true
	provider.client.Transport = customWorkspaceTransport
	return provider, nil
}

func validCustomAPIKey(key string) bool {
	if len(key) == 0 || len(key) > 2048 {
		return false
	}
	for _, char := range key {
		if char < '!' || char > '~' {
			return false
		}
	}
	return true
}

func customWorkspaceEndpoint(raw string) (string, error) {
	if len(raw) > 512 || strings.ContainsAny(raw, "\r\n\t#\\") {
		return "", ErrCustomWorkspaceConfig
	}
	endpoint, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || endpoint.Scheme != "https" || endpoint.Opaque != "" || endpoint.User != nil || endpoint.ForceQuery || endpoint.RawQuery != "" {
		return "", ErrCustomWorkspaceConfig
	}
	host := strings.ToLower(endpoint.Hostname())
	if !customModelHost.MatchString(host) || !strings.Contains(host, ".") || strings.Contains(host, "..") || net.ParseIP(host) != nil ||
		(endpoint.Port() != "" && endpoint.Port() != "443") || strings.ContainsAny(endpoint.Path, "\r\n\\") {
		return "", ErrCustomWorkspaceConfig
	}
	endpoint.Host = host
	endpoint.Path = strings.TrimRight(endpoint.Path, "/")
	endpoint.RawPath = ""
	if !strings.HasSuffix(endpoint.Path, "/chat/completions") {
		endpoint.Path += "/chat/completions"
	}
	return endpoint.String(), nil
}

func dialCustomWorkspaceEndpoint(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, ErrCustomWorkspaceConfig
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host+".")
	if err != nil || len(addresses) == 0 {
		return nil, ErrUnavailable
	}
	// Validate every answer, then dial the validated addresses without a second lookup.
	for _, ip := range addresses {
		if !publicCustomWorkspaceIP(ip) {
			return nil, ErrCustomWorkspaceConfig
		}
	}
	for _, ip := range addresses {
		conn, err := customDialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, ErrUnavailable
}

var excludedCustomNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}

var publicIPv6 = netip.MustParsePrefix("2000::/3")

func publicCustomWorkspaceIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !publicIPv6.Contains(ip)) {
		return false
	}
	for _, network := range excludedCustomNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

func (d *DeepSeek) CheckWorkspaceConnection(ctx context.Context) error {
	if d.apiKey == "" || len(d.models) == 0 {
		return ErrUnavailable
	}
	tools := []ToolDefinition{{Type: "function", Function: ToolFunction{
		Name: "check_connection", Description: "Return the status of this model connection.",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
	}}}
	calls, hasText, _, err := d.streamSingleRound(ctx, d.models[0], []map[string]any{
		{"role": "user", "content": "This is a connection test. Call check_connection or reply OK."},
	}, tools, true, false, nil)
	if err != nil {
		return err
	}
	if !hasText && len(calls) == 0 {
		return ErrResponse
	}
	return nil
}
