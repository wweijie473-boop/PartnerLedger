package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestCustomWorkspaceEndpoint(t *testing.T) {
	for _, address := range []string{
		"https://api.example.com/v1/", "https://api.example.com:443/v1", "https://api.example.com/v1/chat/completions",
	} {
		got, err := customWorkspaceEndpoint(address)
		if err != nil || got != "https://api.example.com/v1/chat/completions" {
			t.Errorf("normalize %q: %q, %v", address, got, err)
		}
	}
	for _, address := range []string{
		"http://api.example.com/v1", "https://localhost/v1", "https://[::1]", "https://192.168.0.1",
		"https://api.example.com:8080", "https://user@api.example.com", "https://api.example.com/v1?key=value",
	} {
		if _, err := customWorkspaceEndpoint(address); err == nil {
			t.Errorf("accepted invalid endpoint %q", address)
		}
	}
}

func TestCustomWorkspaceAddressPolicy(t *testing.T) {
	for _, address := range []string{
		"127.0.0.1", "10.0.0.2", "169.254.169.254", "100.100.100.200", "192.0.2.2",
		"::1", "::ffff:127.0.0.1", "64:ff9b::a00:1", "2001:db8::5", "fc00::1", "fe80::1",
	} {
		if publicCustomWorkspaceIP(netip.MustParseAddr(address)) {
			t.Errorf("accepted non-public address %s", address)
		}
	}
	for _, address := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		if !publicCustomWorkspaceIP(netip.MustParseAddr(address)) {
			t.Errorf("rejected public address %s", address)
		}
	}
}

func TestCustomWorkspaceSendsSelectedModelAndPreservesStreaming(t *testing.T) {
	provider, err := NewCustomWorkspaceProvider(WorkspaceModelConfig{
		Endpoint: "https://api.example.com/v1", Model: "deepseek-flash", APIKey: "ark-fixture-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ark-fixture-key" {
			t.Error("request did not use the user's provider key")
		}
		var request struct {
			Model    string           `json:"model"`
			Stream   bool             `json:"stream"`
			Tools    []ToolDefinition `json:"tools"`
			Thinking json.RawMessage  `json:"thinking"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		if request.Model != "deepseek-flash" || !request.Stream || len(request.Tools) == 0 || len(request.Thinking) != 0 {
			t.Errorf("unexpected model request: %+v", request)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(fixture.Close)
	provider.endpoint = fixture.URL
	provider.client = fixture.Client()
	if err := provider.CheckWorkspaceConnection(t.Context()); err != nil {
		t.Fatal(err)
	}
	var reply string
	exec := func(context.Context, string, json.RawMessage) (string, string, string, error) {
		t.Error("the fixture did not request a tool")
		return "", "", "", nil
	}
	err = provider.StreamWorkspace(t.Context(), "", []ChatMessage{{Role: "user", Content: "你好"}}, exec, StreamCallbacks{
		OnDelta: func(text string) { reply += text },
	})
	if err != nil || reply != "OK" {
		t.Fatalf("custom workspace reply %q, %v", reply, err)
	}
}
