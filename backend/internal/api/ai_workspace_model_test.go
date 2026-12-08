package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCustomWorkspaceModelRequiresSecurePage(t *testing.T) {
	for _, fixture := range []struct {
		name, requestURL, origin, peer string
		allowed                        bool
	}{
		{"direct TLS", "https://portal.example.com/api", "https://portal.example.com", "192.0.2.1:5000", true},
		{"HTTPS reverse proxy", "http://portal.example.com/api", "https://portal.example.com", "127.0.0.1:5000", true},
		{"local development", "http://localhost:5173/api", "http://localhost:5173", "[::1]:5000", true},
		{"public HTTP", "http://portal.example.com/api", "http://portal.example.com", "127.0.0.1:5000", false},
		{"unsolicited Origin", "http://portal.example.com/api", "https://other.example.com", "127.0.0.1:5000", false},
		{"non-local proxy", "http://portal.example.com/api", "https://portal.example.com", "192.0.2.1:5000", false},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, fixture.requestURL, nil)
			request.RemoteAddr = fixture.peer
			request.Header.Set("Origin", fixture.origin)
			request.Header.Set("X-Forwarded-Proto", "https")
			if got := secureWorkspaceModelRequest(request); got != fixture.allowed {
				t.Fatalf("secure model request = %t; want %t", got, fixture.allowed)
			}
		})
	}
}
