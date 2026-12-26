// Copyright 2023 sigma
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package logger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"runtime"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// LevelTrace is the log level below Debug. It is used for high frequency
// polling queries and is only enabled when the configured log level is trace.
const LevelTrace = slog.LevelDebug - 4

// databaseTraceQuietKey is the context key marking a context whose database
// queries are logged at LevelTrace instead of Debug.
type databaseTraceQuietKey struct{}

// WithQuietDatabaseTrace returns a context that downgrades the database trace
// logs of the queries executed with it from debug to trace level. Long running
// pollers use it to keep the debug log readable.
func WithQuietDatabaseTrace(ctx context.Context) context.Context {
	return context.WithValue(ctx, databaseTraceQuietKey{}, true)
}

// databaseTraceQuiet reports whether ctx was marked by WithQuietDatabaseTrace.
func databaseTraceQuiet(ctx context.Context) bool {
	quiet, ok := ctx.Value(databaseTraceQuietKey{}).(bool)
	return ok && quiet
}

// ZLogger is the logger for gorm
type ZLogger struct{}

// LogMode is the log mode
func (l ZLogger) LogMode(logger.LogLevel) logger.Interface {
	return l
}

// Error is the error log
func (l ZLogger) Error(ctx context.Context, msg string, opts ...any) {
	slog.ErrorContext(ctx, formatZLoggerMessage(msg, opts...))
}

// Warn is the warn log
func (l ZLogger) Warn(ctx context.Context, msg string, opts ...any) {
	slog.WarnContext(ctx, formatZLoggerMessage(msg, opts...))
}

// Info is the info log
func (l ZLogger) Info(ctx context.Context, msg string, opts ...any) {
	slog.InfoContext(ctx, formatZLoggerMessage(msg, opts...))
}

func formatZLoggerMessage(msg string, opts ...any) string {
	if len(opts) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, opts...)
}

// Trace is the trace log
func (l ZLogger) Trace(ctx context.Context, begin time.Time, f func() (string, int64), err error) {
	level := databaseTraceLevel(ctx)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		level = slog.LevelError
	}
	if !slog.Default().Enabled(ctx, level) {
		return
	}
	args := []any{"call", databaseTraceCall(ctx), "elapsed", time.Since(begin).String()}
	if err != nil {
		args = append(args, "err", err)
	}

	sql, rows := f()
	if sql != "" {
		args = append(args, "sql", sql)
	}
	if rows > -1 {
		args = append(args, "rows", rows)
	}
	logDatabaseTraceAt(ctx, level, args...)
}

// maxDatabaseTraceCallerDepth caps how many stack frames are collected when
// looking for the business caller.
const maxDatabaseTraceCallerDepth = 15

// databaseTraceSkipPrefixes lists the internal package prefixes that should not
// be reported as the SQL caller site.
var databaseTraceSkipPrefixes = [...]string{
	"github.com/go-sigma/sigma/pkg/dal/",
	"github.com/go-sigma/sigma/pkg/infra/",
	"github.com/go-sigma/sigma/pkg/logger/",
	"github.com/go-sigma/sigma/pkg/utils/",
}

func isDatabaseTraceSkipped(file string) bool {
	for _, prefix := range databaseTraceSkipPrefixes {
		if strings.HasPrefix(file, prefix) {
			return true
		}
	}
	return false
}

// frameIterator is satisfied by *runtime.Frames; tests provide a fake.
type frameIterator interface {
	Next() (runtime.Frame, bool)
}

// normalizeDatabaseTraceFile converts a runtime frame path into the module
// path form used by the skip list. It accepts both -trimpath module paths and
// absolute build paths.
func normalizeDatabaseTraceFile(file string) (string, bool) {
	file = strings.ReplaceAll(file, "\\", "/")
	const modulePrefix = "github.com/go-sigma/sigma/"
	if idx := strings.Index(file, modulePrefix); idx >= 0 {
		return file[idx:], true
	}
	if idx := strings.Index(file, "/sigma/pkg/"); idx >= 0 {
		return modulePrefix[:len(modulePrefix)-1] + file[idx+len("/sigma"):], true
	}
	return file, false
}

// databaseTraceCall reports the caller site used for gorm trace logs. When ctx
// is marked quiet, or the active log level is not debug/trace, it returns
// "database" without walking the stack.
func databaseTraceCall(ctx context.Context) string {
	if databaseTraceQuiet(ctx) {
		return "database"
	}
	return databaseTraceCallFrom(ctx, runtime.Callers, func(pcs []uintptr) frameIterator {
		return runtime.CallersFrames(pcs)
	})
}

// databaseTraceCallFrom is the testable core of databaseTraceCall. callers and
// frames are runtime.Callers and runtime.CallersFrames in production and fakes
// in tests.
func databaseTraceCallFrom(ctx context.Context, callers func(skip int, pc []uintptr) int, frames func(pc []uintptr) frameIterator) string {
	if !slog.Default().Enabled(ctx, slog.LevelDebug) {
		return "database"
	}

	var pcs [maxDatabaseTraceCallerDepth]uintptr
	n := callers(2, pcs[:])
	if n == 0 {
		return "database"
	}

	iter := frames(pcs[:n])
	for {
		frame, more := iter.Next()
		file, ok := normalizeDatabaseTraceFile(frame.File)
		if ok && strings.HasPrefix(file, "github.com/go-sigma/sigma/pkg/") {
			if isDatabaseTraceSkipped(file) {
				if !more {
					break
				}
				continue
			}
			dir, name := path.Split(file)
			return fmt.Sprintf("%s:%d", path.Join(path.Base(dir), name), frame.Line)
		}
		if !more {
			break
		}
	}
	return "database"
}

// databaseTraceLevel returns the level used for database trace logs. Queries
// issued by pollers are downgraded one level below debug so that they only show
// up when trace logging is enabled.
func databaseTraceLevel(ctx context.Context) slog.Level {
	if databaseTraceQuiet(ctx) {
		return LevelTrace
	}
	return slog.LevelDebug
}

func logDatabaseTrace(ctx context.Context, args ...any) {
	logDatabaseTraceAt(ctx, databaseTraceLevel(ctx), args...)
}

func logDatabaseTraceAt(ctx context.Context, level slog.Level, args ...any) {
	if !slog.Default().Enabled(ctx, level) {
		return
	}
	record := slog.NewRecord(time.Now(), level, "call database", 0)
	record.Add(args...)
	_ = slog.Default().Handler().Handle(ctx, record)
}
