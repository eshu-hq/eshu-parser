// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package shared

import "log/slog"

var discardLogger = slog.New(slog.DiscardHandler)

// LoggerOrDiscard returns logger when non-nil, or a no-op logger backed by
// slog.DiscardHandler so library packages never emit to slog.Default().
func LoggerOrDiscard(logger *slog.Logger) *slog.Logger {
	if logger != nil {
		return logger
	}
	return discardLogger
}

// LoggerOrDiscard returns o.Logger when non-nil, or a no-op logger backed by
// slog.DiscardHandler so library packages never emit to slog.Default().
func (o Options) LoggerOrDiscard() *slog.Logger {
	return LoggerOrDiscard(o.Logger)
}
