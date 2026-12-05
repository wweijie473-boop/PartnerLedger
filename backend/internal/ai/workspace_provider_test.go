package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestWorkspaceProviderPrefersMaaSAndFallsBack(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusBadGateway} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload struct {
					Model          string          `json:"model"`
					ResponseFormat json.RawMessage `json:"response_format"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != "maas-model" ||
					len(payload.ResponseFormat) != 0 || r.Header.Get("Authorization") != "Bearer maas-key" {
					t.Error("MaaS request has incorrect model, format or credentials")
				}
				if status != http.StatusOK {
					w.WriteHeader(status)
					return
				}
				writeRequirementReply(w, 120)
			}))
			defer primary.Close()
			var backupCalls atomic.Int32
			backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				backupCalls.Add(1)
				if r.Header.Get("Authorization") != "Bearer backup-key" {
					t.Error("backup did not use its own credentials")
				}
				writeRequirementReply(w, 180)
			}))
			defer backup.Close()
			provider := NewWorkspaceProvider(NewMaaSProvider(primary.URL, "maas-key", "maas-model"),
				NewProvider(backup.URL, "backup-key", "backup-model"))
			got, err := provider.ParseRequirement(context.Background(), "制造企业需要升级 ERP")
			count, wantCalls := 120, int32(0)
			if status != http.StatusOK {
				count, wantCalls = 180, 1
			}
			if err != nil || got.EmployeeCount == nil || *got.EmployeeCount != count || backupCalls.Load() != wantCalls {
				t.Fatalf("result=%+v, backup calls=%d, err=%v", got, backupCalls.Load(), err)
			}
		})
	}
}

func writeRequirementReply(w http.ResponseWriter, employeeCount int) {
	content := fmt.Sprintf(`{"enterprise_type":"制造业","employee_count":%d,"required_modules":["库存"],"missing_fields":[],"follow_up_questions":[]}`, employeeCount)
	_, _ = fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, content)
}

func TestWorkspaceProviderStreamsBackupOnlyBeforeVisibleOutput(t *testing.T) {
	for _, partial := range []bool{false, true} {
		name := "fails before output"
		if partial {
			name = "fails after visible output"
		}
		t.Run(name, func(t *testing.T) {
			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if !partial {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Content-Length", "1024")
				_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial result\"}}]}\n\n")
			}))
			defer primary.Close()
			var backupCalls atomic.Int32
			backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				backupCalls.Add(1)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"backup result\"}}]}\n\ndata: [DONE]\n\n")
			}))
			defer backup.Close()
			provider := NewWorkspaceProvider(NewMaaSProvider(primary.URL, "maas-key", "maas-model"),
				NewProvider(backup.URL, "backup-key", "backup-model"))
			var answer, completedModel string
			err := provider.StreamWorkspaceWithConfig(context.Background(), AgentStreamConfig{RawRouteMode: true},
				[]ChatMessage{{Role: "user", Content: "查询订单"}}, nil, StreamCallbacks{
					OnDelta: func(delta string) { answer += delta },
					OnDone:  func(_ []string, model string) { completedModel = model },
				})
			if partial {
				if err == nil || answer != "partial result" || backupCalls.Load() != 0 || completedModel != "" {
					t.Fatalf("unexpected retry after visible output: %q, calls=%d, err=%v", answer, backupCalls.Load(), err)
				}
				return
			}
			if err != nil || answer != "backup result" || backupCalls.Load() != 1 || completedModel != "backup-model" {
				t.Fatalf("unexpected backup stream: %q, model=%s, calls=%d, err=%v", answer, completedModel, backupCalls.Load(), err)
			}
		})
	}
}
