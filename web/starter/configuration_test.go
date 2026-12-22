/*
 * Copyright 2023 the original author or authors.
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

package starter

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go-spring.dev/spring/gs"
	"go-spring.dev/spring/gs/cond"
	"go-spring.dev/spring/internal/utils/assert"
	"go-spring.dev/web"
)

func newTestApp(opts ...gs.AppOption) *gs.App {
	baseOpts := []gs.AppOption{gs.WithoutSystemEnv(), gs.WithoutCmdArgs(), gs.WithoutBanner()}
	app := gs.NewApp(append(baseOpts, opts...)...)
	app.Configuration(new(serverConfiguration)).
		On(cond.OnProperty("http.addr"))
	return app
}

type emptyLocator struct{}

func (emptyLocator) Locate(string) ([]gs.Resource, error) {
	return nil, nil
}

func getFreeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.Nil(t, err)
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestServerConfigurationDisabledWithoutAddr(t *testing.T) {
	app := newTestApp()

	var checked bool
	app.Provide(func(ctx gs.Context) *struct{} {
		var srv *web.Server
		err := ctx.Get(&srv)
		assert.Error(t, err, "can't find bean")
		checked = true
		return &struct{}{}
	})

	assert.Nil(t, app.Start(context.Background(), &emptyLocator{}))
	assert.True(t, checked)
	assert.Nil(t, app.Stop(context.Background()))
}

type testEndpoint struct {
	Router web.Router `autowire:""`
}

func (e *testEndpoint) OnInit(ctx context.Context) error {
	e.Router.Get("/ping", func(ctx context.Context) string {
		return "pong"
	})
	return nil
}

func TestServerConfigurationStartAndStop(t *testing.T) {
	addr := getFreeAddr(t)

	app := newTestApp()
	_ = app.Property("http.addr", addr)
	app.Object(new(testEndpoint))

	assert.Nil(t, app.Start(context.Background(), &emptyLocator{}))

	// Wait until the server accepts HTTP connections.
	var resp *http.Response
	var err error
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err = http.Get("http://" + addr + "/ping")
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	assert.Nil(t, err)
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Nil(t, err)
	assert.Equal(t, resp.StatusCode, http.StatusOK)
	assert.Equal(t, strings.TrimSpace(string(body)), `{"code":0,"data":"pong"}`)

	assert.Nil(t, app.Stop(context.Background()))
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestServerConfigurationBindFailureLogsError(t *testing.T) {
	// Occupy a local port so web.Server.Run() fails with bind error.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.Nil(t, err)
	defer ln.Close()

	var logs syncBuf
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	app := newTestApp(gs.WithLogger("web-test", logger, true))
	_ = app.Property("http.addr", ln.Addr().String())

	assert.Nil(t, app.Start(context.Background(), &emptyLocator{}))

	// Wait briefly for background goroutine to log bind error.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(logs.String(), "failed to start http server") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	assert.True(t, strings.Contains(logs.String(), "failed to start http server"))
	assert.Nil(t, app.Stop(context.Background()))
}

type slowEndpoint struct {
	Router  web.Router `autowire:""`
	entered chan struct{}
	release chan struct{}
}

func (e *slowEndpoint) OnInit(ctx context.Context) error {
	e.Router.Get("/slow", func(ctx context.Context) string {
		close(e.entered)
		<-e.release
		return "done"
	})
	return nil
}

func TestServerConfigurationShutdownTimeoutLogsError(t *testing.T) {
	addr := getFreeAddr(t)

	var logs syncBuf
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	app := newTestApp(gs.WithLogger("web-shutdown", logger, true))
	_ = app.Property("http.addr", addr)
	_ = app.Property("spring.app.shutdown-timeout", "30ms")

	ep := &slowEndpoint{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	defer close(ep.release)
	app.Object(ep)

	assert.Nil(t, app.Start(context.Background(), &emptyLocator{}))

	// Trigger an in-flight slow request so Shutdown exceeds the 30ms deadline.
	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			resp, err := http.Get("http://" + addr + "/slow")
			if err == nil {
				_ = resp.Body.Close()
				return
			}
			select {
			case <-ep.entered:
				return
			default:
				time.Sleep(15 * time.Millisecond)
			}
		}
	}()

	select {
	case <-ep.entered:
	case <-time.After(2 * time.Second):
		_ = app.Stop(context.Background())
		t.Fatal("slow handler was never reached")
	}

	assert.Nil(t, app.Stop(context.Background()))
	assert.True(t, strings.Contains(logs.String(), "http server shutdown failed"))
}
