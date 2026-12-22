/*
 * Copyright 2019 the original author or authors.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *      https://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package log

import (
	"bytes"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"go-spring.dev/spring/internal/utils/assert"
)

func TestDefaultLogger(t *testing.T) {
	primary := GetLogger("")
	assert.NotNil(t, primary)

	named := GetLogger("go-spring")
	assert.NotNil(t, named)
	// Emit a record on the default logger to exercise its ReplaceAttr source-path formatter.
	named.Info("default-logger-smoke")

	missing := GetLogger("non-existent-logger")
	assert.Nil(t, missing)
}

func TestSetAndGetLogger(t *testing.T) {
	var buf bytes.Buffer
	custom := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	SetLogger("test-custom", custom)
	defer loggers.Delete("test-custom")
	got := GetLogger("test-custom")
	assert.NotNil(t, got)
	got.Info("hello-custom")
	assert.True(t, strings.Contains(buf.String(), "hello-custom"))
	assert.True(t, strings.Contains(buf.String(), "logger=test-custom"))

	// Save current primary to restore after test.
	origPrimary, _ := loggers.Load("")
	defer func() {
		loggers.Delete("test-primary")
		if origPrimary != nil {
			loggers.Store("", origPrimary)
		}
	}()

	var pBuf bytes.Buffer
	primaryCustom := slog.New(slog.NewJSONHandler(&pBuf, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	SetLogger("test-primary", primaryCustom, true)

	gotPrimary := GetLogger("")
	assert.NotNil(t, gotPrimary)
	gotPrimary.Info("hello-primary")
	assert.True(t, strings.Contains(pBuf.String(), `"msg":"hello-primary"`))
	assert.True(t, strings.Contains(pBuf.String(), `"logger":"test-primary"`))
}

func TestLoggerConcurrency(t *testing.T) {
	defer loggers.Delete("concurrent-logger")
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l := slog.New(slog.NewTextHandler(io.Discard, nil))
			name := "concurrent-logger"
			SetLogger(name, l)
			got := GetLogger(name)
			assert.NotNil(t, got)
			got.Info("concurrent-msg")
		}()
	}
	wg.Wait()
}
