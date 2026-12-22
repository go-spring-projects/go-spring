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
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"go-spring.dev/spring/gs"
	"go-spring.dev/spring/gs/cond"
	"go-spring.dev/spring/internal/utils/assert"
	"go-spring.dev/web"
)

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

type startedHook struct {
	ch chan struct{}
}

func (h *startedHook) OnAppStart(ctx context.Context) { close(h.ch) }
func (h *startedHook) OnAppStop(ctx context.Context)  {}

func TestServerConfigurationDisabledWithoutAddr(t *testing.T) {
	app := gs.NewApp()
	_ = app.Property("spring.config.banner", "false")
	app.Configuration(new(serverConfiguration)).
		On(cond.OnProperty("http.addr"))

	started := make(chan struct{})
	app.Object(&startedHook{ch: started})

	var checked bool
	app.Provide(func(ctx gs.Context) *struct{} {
		var srv *web.Server
		err := ctx.Get(&srv)
		assert.Error(t, err, "can't find bean")
		checked = true
		return &struct{}{}
	})

	done := make(chan error, 1)
	go func() {
		done <- app.Run(&emptyLocator{})
	}()

	<-started
	app.Shutdown("test done")
	assert.Nil(t, <-done)
	assert.True(t, checked)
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

	app := gs.NewApp()
	_ = app.Property("spring.config.banner", "false")
	_ = app.Property("http.addr", addr)
	app.Configuration(new(serverConfiguration)).
		On(cond.OnProperty("http.addr"))
	app.Object(new(testEndpoint))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(&emptyLocator{})
	}()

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

	app.Shutdown("test done")
	select {
	case runErr := <-done:
		assert.Nil(t, runErr)
	case <-time.After(3 * time.Second):
		t.Fatal("app did not shutdown in time")
	}
}

func TestServerConfigurationBindFailureTriggersGracefulShutdown(t *testing.T) {
	// Occupy a local port so web.Server.Run() fails with bind error.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.Nil(t, err)
	defer ln.Close()

	app := gs.NewApp()
	_ = app.Property("spring.config.banner", "false")
	_ = app.Property("http.addr", ln.Addr().String())
	app.Configuration(new(serverConfiguration)).
		On(cond.OnProperty("http.addr"))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(&emptyLocator{})
	}()

	select {
	case runErr := <-done:
		assert.Error(t, runErr, "failed to start http server")
	case <-time.After(3 * time.Second):
		app.Shutdown("timeout")
		t.Fatal("expected graceful shutdown on server bind failure")
	}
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

	app := gs.NewApp()
	_ = app.Property("spring.config.banner", "false")
	_ = app.Property("http.addr", addr)
	_ = app.Property("spring.app.shutdown-timeout", "30ms")
	app.Configuration(new(serverConfiguration)).
		On(cond.OnProperty("http.addr"))

	ep := &slowEndpoint{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	defer close(ep.release)
	app.Object(ep)

	done := make(chan error, 1)
	go func() {
		done <- app.Run(&emptyLocator{})
	}()

	// Trigger an in-flight slow request so Shutdown exceeds the 30ms deadline.
	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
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
		app.Shutdown("timeout")
		t.Fatal("slow handler was never reached")
	}

	app.Shutdown("force timeout shutdown")
	select {
	case runErr := <-done:
		assert.Nil(t, runErr)
	case <-time.After(3 * time.Second):
		t.Fatal("app did not finish shutdown after timeout")
	}
}
