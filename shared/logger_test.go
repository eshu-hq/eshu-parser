// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package shared

import (
	"context"
	"log/slog"
	"sync"
	"testing"
)

type captureHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *captureHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }

func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r.Clone())
	return nil
}

func (h *captureHandler) WithAttrs(_ []slog.Attr) slog.Handler { return h }
func (h *captureHandler) WithGroup(_ string) slog.Handler      { return h }

func (h *captureHandler) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.records)
}

func TestLoggerOrDiscardReturnsInjectedLogger(t *testing.T) {
	t.Parallel()

	handler := &captureHandler{}
	injected := slog.New(handler)

	if got := LoggerOrDiscard(injected); got != injected {
		t.Fatalf("LoggerOrDiscard(injected) = %p, want %p", got, injected)
	}
	if got := (Options{Logger: injected}).LoggerOrDiscard(); got != injected {
		t.Fatalf("Options{Logger: injected}.LoggerOrDiscard() = %p, want %p", got, injected)
	}

	LoggerOrDiscard(injected).Warn("probe")
	if got := handler.count(); got != 1 {
		t.Fatalf("captured %d records, want 1", got)
	}
}

// NOTE: does not call t.Parallel() because it temporarily overrides slog.Default().
func TestLoggerOrDiscardNilDoesNotLeakToDefault(t *testing.T) {
	t.Setenv("ESHU_TEST_GLOBAL_LOG_CAPTURE", "1")
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	defaultHandler := &captureHandler{}
	slog.SetDefault(slog.New(defaultHandler))

	LoggerOrDiscard(nil).Warn("should be discarded")
	(Options{}).LoggerOrDiscard().Error("should also be discarded")

	if got := defaultHandler.count(); got != 0 {
		t.Fatalf("slog.Default() captured %d records, want 0", got)
	}
}
