package ai

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"
)

const (
	primaryResponseTimeout = 10 * time.Second
	primaryStreamTimeout   = 15 * time.Second
)

// WorkspaceProvider uses MaaS for text and the existing provider for backup and speech recognition.
type WorkspaceProvider struct {
	primary *DeepSeek
	backup  *DeepSeek
}

func NewWorkspaceProvider(primary, backup *DeepSeek) *WorkspaceProvider {
	return &WorkspaceProvider{primary: primary, backup: backup}
}

func (p *WorkspaceProvider) ParseRequirement(ctx context.Context, text string) (Requirement, error) {
	return requestWithFallback(ctx, p, func(ctx context.Context, model *DeepSeek) (Requirement, error) {
		return model.ParseRequirement(ctx, text)
	})
}

func (p *WorkspaceProvider) RouteWorkspace(ctx context.Context, text string) (WorkspaceRoute, error) {
	return requestWithFallback(ctx, p, func(ctx context.Context, model *DeepSeek) (WorkspaceRoute, error) {
		return model.RouteWorkspace(ctx, text)
	})
}

func (p *WorkspaceProvider) ChatWorkspace(ctx context.Context, snapshot string, history []ChatMessage) (ChatResponse, error) {
	return requestWithFallback(ctx, p, func(ctx context.Context, model *DeepSeek) (ChatResponse, error) {
		return model.ChatWorkspace(ctx, snapshot, history)
	})
}

func (p *WorkspaceProvider) TranscribeAudio(ctx context.Context, audioBase64, format string) (string, error) {
	return p.backup.TranscribeAudio(ctx, audioBase64, format)
}

func requestWithFallback[T any](ctx context.Context, p *WorkspaceProvider, request func(context.Context, *DeepSeek) (T, error)) (T, error) {
	primaryCtx, cancel := context.WithTimeout(ctx, primaryResponseTimeout)
	result, err := request(primaryCtx, p.primary)
	cancel()
	if !p.canRetry(ctx, err) {
		return result, err
	}
	log.Print("MaaS request failed, switching to backup model provider")
	return request(ctx, p.backup)
}

func (p *WorkspaceProvider) canRetry(ctx context.Context, err error) bool {
	return p.backup.apiKey != "" && ctx.Err() == nil &&
		(errors.Is(err, ErrUnavailable) || errors.Is(err, ErrResponse))
}

func (p *WorkspaceProvider) StreamWorkspace(ctx context.Context, actorHeader string, history []ChatMessage, exec ToolExecutor, cb StreamCallbacks) error {
	return p.streamWithFallback(ctx, cb, func(ctx context.Context, model *DeepSeek, cb StreamCallbacks) error {
		return model.StreamWorkspace(ctx, actorHeader, history, exec, cb)
	})
}

func (p *WorkspaceProvider) StreamWorkspaceWithConfig(ctx context.Context, cfg AgentStreamConfig, history []ChatMessage, exec ToolExecutor, cb StreamCallbacks) error {
	return p.streamWithFallback(ctx, cb, func(ctx context.Context, model *DeepSeek, cb StreamCallbacks) error {
		return model.StreamWorkspaceWithConfig(ctx, cfg, history, exec, cb)
	})
}

func (p *WorkspaceProvider) streamWithFallback(ctx context.Context, cb StreamCallbacks, stream func(context.Context, *DeepSeek, StreamCallbacks) error) error {
	primaryCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(primaryStreamTimeout, cancel)
	defer timer.Stop()
	started := false
	markStarted := func() {
		started = true
		timer.Stop()
	}
	primaryCB := cb
	primaryCB.OnDelta = func(delta string) {
		markStarted()
		if cb.OnDelta != nil {
			cb.OnDelta(delta)
		}
	}
	primaryCB.OnRoute = func(route WorkspaceRoute) {
		markStarted()
		if cb.OnRoute != nil {
			cb.OnRoute(route)
		}
	}
	primaryCB.OnRawRoute = func(raw json.RawMessage) {
		markStarted()
		if cb.OnRawRoute != nil {
			cb.OnRawRoute(raw)
		}
	}
	err := stream(primaryCtx, p.primary, primaryCB)
	cancel()
	if started || !p.canRetry(ctx, err) {
		return err
	}
	log.Print("MaaS stream failed, switching to backup model provider")
	if cb.OnStatus != nil {
		cb.OnStatus("主模型暂时不可用，正在切换备用模型")
	}
	return stream(ctx, p.backup, cb)
}
