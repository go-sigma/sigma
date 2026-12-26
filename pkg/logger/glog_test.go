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
	"bytes"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type MockWriter struct {
	Entries []map[string]any
	buf     bytes.Buffer
}

func NewMockWriter() *MockWriter {
	return &MockWriter{Entries: make([]map[string]any, 0)}
}

func (m *MockWriter) Write(p []byte) (int, error) {
	entry := map[string]any{}
	if err := json.Unmarshal(p, &entry); err != nil {
		panic(fmt.Sprintf("Failed to parse JSON %v: %s", p, err.Error()))
	}
	m.Entries = append(m.Entries, entry)
	return len(p), nil
}

func (m *MockWriter) Reset() {
	m.Entries = make([]map[string]any, 0)
	m.buf.Reset()
}

func Test_Logger_Sqlite(t *testing.T) {
	writer := NewMockWriter()
	prev := slog.Default()
	defer slog.SetDefault(prev)
	lg := slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: slog.LevelDebug}))
	slog.SetDefault(lg)

	ctx := t.Context()

	now := time.Now()

	zLogger := ZLogger{}

	assert.NotNil(t, zLogger.LogMode(0))

	zLogger.Error(ctx, "error %s", "error")
	zLogger.Warn(ctx, "warn %s", "warn")
	zLogger.Info(ctx, "info %s", "info")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{NowFunc: func() time.Time { return now }, Logger: zLogger})
	if err != nil {
		panic(err)
	}
	db = db.WithContext(ctx)

	type Post struct {
		Title, Body string
	}
	db.AutoMigrate(&Post{}) // nolint: errcheck

	cases := []struct {
		run    func() error
		sql    string
		err_ok bool
	}{
		{
			run: func() error { return db.Create(&Post{Title: "awesome"}).Error },
			sql: fmt.Sprintf(
				"INSERT INTO `posts` (`title`,`body`) VALUES (%q,%q)",
				"awesome", "",
			),
			err_ok: false,
		},
		{
			run:    func() error { return db.Model(&Post{}).Find(&[]*Post{}).Error },
			sql:    "SELECT * FROM `posts`",
			err_ok: false,
		},
		{
			run: func() error {
				return db.Where(&Post{Title: "awesome", Body: "This is awesome post !"}).First(&Post{}).Error
			},
			sql: fmt.Sprintf(
				"SELECT * FROM `posts` WHERE `posts`.`title` = %q AND `posts`.`body` = %q ORDER BY `posts`.`title` LIMIT 1",
				"awesome", "This is awesome post !",
			),
			err_ok: true,
		},
		{
			run:    func() error { return db.Raw("THIS is,not REAL sql").Scan(&Post{}).Error },
			sql:    "THIS is,not REAL sql",
			err_ok: true,
		},
	}

	for _, c := range cases {
		writer.Reset()

		err := c.run()
		if err != nil && !c.err_ok {
			t.Fatalf("Unexpected error: %s (%T)", err, err)
		}

		entries := writer.Entries
		if got, want := len(entries), 1; got != want {
			t.Errorf("Logger logged %d items, want %d items", got, want)
		} else {
			fieldByName := entries[0]
			if got, want := fieldByName["msg"].(string), "call database"; got != want {
				t.Errorf("Logged msg was %q, want %q", got, want)
			}
			if _, ok := fieldByName["source"]; ok {
				t.Errorf("Logged source was present, want omitted")
			}
			if _, ok := fieldByName["call"]; !ok {
				t.Errorf("Logged call was absent, want present")
			}
			if got, want := fieldByName["sql"].(string), c.sql; got != want {
				t.Errorf("Logged sql was %q, want %q", got, want)
			}
		}
	}
}

func TestLogDatabaseTraceDisabled(t *testing.T) {
	writer := NewMockWriter()
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: slog.LevelInfo})))

	logDatabaseTrace(t.Context(), "sql", "select 1")

	require.Empty(t, writer.Entries)
}

func TestLogDatabaseTraceQuiet(t *testing.T) {
	writer := NewMockWriter()
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx := WithQuietDatabaseTrace(t.Context())

	// Quiet database traces are below the debug level, so a debug handler drops them.
	slog.SetDefault(slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: slog.LevelDebug})))
	logDatabaseTrace(ctx, "sql", "select 1")
	require.Empty(t, writer.Entries)

	// They show up again when trace logging is enabled.
	slog.SetDefault(slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: LevelTrace})))
	logDatabaseTrace(ctx, "sql", "select 1")
	require.Len(t, writer.Entries, 1)
	require.Equal(t, "call database", writer.Entries[0]["msg"])
}

func TestZLoggerTraceWithError(t *testing.T) {
	writer := NewMockWriter()
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: slog.LevelDebug})))

	called := false
	ZLogger{}.Trace(t.Context(), time.Now(), func() (string, int64) {
		called = true
		return "SELECT 1", 0
	}, fmt.Errorf("query failed"))

	require.True(t, called)
	require.Len(t, writer.Entries, 1)
	entry := writer.Entries[0]
	require.Equal(t, "ERROR", entry["level"])
	require.Equal(t, "call database", entry["msg"])
	require.Equal(t, "SELECT 1", entry["sql"])
	require.Equal(t, "query failed", entry["err"])
	require.NotEmpty(t, entry["call"])
}

func TestZLoggerTraceErrorAtInfoLevel(t *testing.T) {
	writer := NewMockWriter()
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: slog.LevelInfo})))

	called := false
	ZLogger{}.Trace(t.Context(), time.Now(), func() (string, int64) {
		called = true
		return "SELECT 1", 0
	}, fmt.Errorf("query failed"))

	require.True(t, called)
	require.Len(t, writer.Entries, 1)
	entry := writer.Entries[0]
	require.Equal(t, "ERROR", entry["level"])
	require.Equal(t, "query failed", entry["err"])
	require.Equal(t, "SELECT 1", entry["sql"])

	// Normal queries stay at trace/debug level and are not logged at info.
	writer.Reset()
	called = false
	ZLogger{}.Trace(t.Context(), time.Now(), func() (string, int64) {
		called = true
		return "SELECT 2", 0
	}, nil)
	require.False(t, called)
	require.Empty(t, writer.Entries)
}

func TestZLoggerTraceRecordNotFound(t *testing.T) {
	writer := NewMockWriter()
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: slog.LevelInfo})))

	called := false
	ZLogger{}.Trace(t.Context(), time.Now(), func() (string, int64) {
		called = true
		return "SELECT 1", 0
	}, gorm.ErrRecordNotFound)

	require.False(t, called)
	require.Empty(t, writer.Entries)
}

func TestZLoggerMessageWithPercent(t *testing.T) {
	writer := NewMockWriter()
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: slog.LevelDebug})))

	logError := ZLogger{}.Error
	logWarn := ZLogger{}.Warn
	logError(t.Context(), "disk 95% full")
	logWarn(t.Context(), "warn 50%")
	ZLogger{}.Info(t.Context(), "info %s %d", "value", 3)

	require.Len(t, writer.Entries, 3)
	require.Equal(t, "disk 95% full", writer.Entries[0]["msg"])
	require.Equal(t, "warn 50%", writer.Entries[1]["msg"])
	require.Equal(t, "info value 3", writer.Entries[2]["msg"])
}

func TestDatabaseTraceCallDebug(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	slog.SetDefault(slog.New(slog.NewJSONHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: slog.LevelDebug})))
	require.NotEmpty(t, databaseTraceCall(t.Context()))

	// A quiet context never walks the stack.
	require.Equal(t, "database", databaseTraceCall(WithQuietDatabaseTrace(t.Context())))

	slog.SetDefault(slog.New(slog.NewJSONHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: LevelTrace})))
	require.NotEmpty(t, databaseTraceCall(t.Context()))

	slog.SetDefault(slog.New(slog.NewJSONHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: slog.LevelInfo})))
	require.Equal(t, "database", databaseTraceCall(t.Context()))
}

type fakeFrameIterator struct {
	frames []runtime.Frame
	index  int
}

func (f *fakeFrameIterator) Next() (runtime.Frame, bool) {
	if f.index >= len(f.frames) {
		return runtime.Frame{}, false
	}
	frame := f.frames[f.index]
	f.index++
	return frame, f.index < len(f.frames)
}

func TestDatabaseTraceCallFromAbsolutePath(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: slog.LevelDebug})))

	frames := []runtime.Frame{
		{File: "/workspace/sigma/pkg/logger/glog.go", Line: 1},
		{File: "/workspace/sigma/pkg/dal/query/user.gen.go", Line: 2},
		{File: "/workspace/sigma/pkg/service/analytics/analytics.go", Line: 3},
	}
	callers := func(_ int, pcs []uintptr) int { return len(pcs) }
	frameFunc := func(_ []uintptr) frameIterator {
		return &fakeFrameIterator{frames: frames}
	}
	require.Equal(t, "analytics/analytics.go:3", databaseTraceCallFrom(t.Context(), callers, frameFunc))
}

func TestDatabaseTraceCallFrom(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	// At debug level, excluded frames are skipped and the first business frame wins.
	slog.SetDefault(slog.New(slog.NewJSONHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: slog.LevelDebug})))
	frames := []runtime.Frame{
		{File: "github.com/go-sigma/sigma/pkg/logger/glog.go", Line: 1},
		{File: "github.com/go-sigma/sigma/pkg/dal/query/user.gen.go", Line: 2},
		{File: "github.com/go-sigma/sigma/pkg/dal/repository/registry/artifact.go", Line: 3},
		{File: "github.com/go-sigma/sigma/pkg/dal/repository/builder/builder.go", Line: 4},
		{File: "github.com/go-sigma/sigma/pkg/infra/workq/workq_database.go", Line: 5},
		{File: "github.com/go-sigma/sigma/pkg/utils/utils.go", Line: 6},
		{File: "github.com/go-sigma/sigma/pkgfoo/foo.go", Line: 7},
		{File: "github.com/go-sigma/sigma/pkg/service/analytics/analytics.go", Line: 8},
	}
	callers := func(_ int, pcs []uintptr) int { return len(pcs) }
	frameFunc := func(_ []uintptr) frameIterator {
		return &fakeFrameIterator{frames: frames}
	}
	require.Equal(t, "analytics/analytics.go:8", databaseTraceCallFrom(t.Context(), callers, frameFunc))

	// The walk stops when the stack is exhausted.
	require.Equal(t, "database", databaseTraceCallFrom(t.Context(),
		func(_ int, _ []uintptr) int { return 0 },
		func(_ []uintptr) frameIterator { return &fakeFrameIterator{} },
	))

	// Above debug level the stack is never walked.
	slog.SetDefault(slog.New(slog.NewJSONHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: slog.LevelInfo})))
	require.Equal(t, "database", databaseTraceCallFrom(t.Context(),
		func(int, []uintptr) int {
			t.Fatal("callers must not be invoked above debug level")
			return 0
		},
		func([]uintptr) frameIterator {
			t.Fatal("frames must not be built above debug level")
			return nil
		},
	))
}
