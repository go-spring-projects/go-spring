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
	// Emit a record on the default logger, including a user "source" attr, to ensure ReplaceAttr never panics.
	named.Info("default-logger-smoke", slog.String("source", "yaml"))

	missing := GetLogger("non-existent-logger")
	assert.Nil(t, missing)
}

func TestSetAndGetLogger(t *testing.T) {
	var buf bytes.Buffer
	custom := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	SetLogger("test-custom", custom)
	defer defaultRegistry.Delete("test-custom")
	got := GetLogger("test-custom")
	assert.NotNil(t, got)
	got.Info("hello-custom")
	assert.True(t, strings.Contains(buf.String(), "hello-custom"))
	assert.True(t, strings.Contains(buf.String(), "logger=test-custom"))

	// Save current primary to restore after test.
	defaultRegistry.mu.RLock()
	origPrimary := defaultRegistry.primary
	defaultRegistry.mu.RUnlock()
	defer func() {
		defaultRegistry.Delete("test-primary")
		defaultRegistry.mu.Lock()
		defaultRegistry.primary = origPrimary
		defaultRegistry.mu.Unlock()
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

func TestLoggerRegistryIsolation(t *testing.T) {
	regA := NewRegistry()
	regB := NewRegistry()

	var bufA, bufB bytes.Buffer
	regA.SetLogger("appA", slog.New(slog.NewTextHandler(&bufA, nil)), true)
	regB.SetLogger("appB", slog.New(slog.NewTextHandler(&bufB, nil)), true)

	assert.NotNil(t, regA.GetLogger("appA"))
	assert.Nil(t, regA.GetLogger("appB"))
	assert.NotNil(t, regB.GetLogger("appB"))
	assert.Nil(t, regB.GetLogger("appA"))

	regA.GetLogger("").Info("from-A")
	regB.GetLogger("").Info("from-B")
	assert.True(t, strings.Contains(bufA.String(), "from-A"))
	assert.False(t, strings.Contains(bufA.String(), "from-B"))
	assert.True(t, strings.Contains(bufB.String(), "from-B"))
	assert.False(t, strings.Contains(bufB.String(), "from-A"))

	// Updating primary logger by name keeps primary alias in sync.
	var bufA2 bytes.Buffer
	regA.SetLogger("appA", slog.New(slog.NewTextHandler(&bufA2, nil)))
	regA.GetLogger("").Info("from-A2")
	assert.True(t, strings.Contains(bufA2.String(), "from-A2"))

	// Unnamed logger does not append an empty logger="" attribute.
	var emptyReg Registry
	var emptyBuf bytes.Buffer
	emptyReg.SetLogger("", slog.New(slog.NewTextHandler(&emptyBuf, nil)))
	emptyReg.GetLogger("").Info("no-name")
	assert.True(t, strings.Contains(emptyBuf.String(), "no-name"))
	assert.False(t, strings.Contains(emptyBuf.String(), "logger="))

	regA.Delete("appA")
	assert.Nil(t, regA.GetLogger("appA"))
	// Deleting primary logger also clears primary "" alias.
	assert.Nil(t, regA.GetLogger(""))

	// Setting nil logger is safely ignored.
	regA.SetLogger("nil-log", nil, true)
	assert.Nil(t, regA.GetLogger("nil-log"))
	assert.Nil(t, regA.GetLogger(""))
}

func TestLoggerConcurrency(t *testing.T) {
	defer defaultRegistry.Delete("concurrent-logger")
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
