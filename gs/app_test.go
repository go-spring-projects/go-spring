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

package gs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-spring.dev/spring/conf"
	"go-spring.dev/spring/gs/cond"
	"go-spring.dev/spring/internal/utils/assert"
)

func startApplication(t *testing.T, cfgLocation string, fn func(Context)) *App {
	t.Helper()

	app := NewApp()
	t.Setenv("GS_SPRING_CONFIG_BANNER", "true")
	t.Setenv("GS_SPRING_CONFIG_LOCATIONS", cfgLocation)

	type PandoraAware struct{}
	app.Provide(func(b Context) PandoraAware {
		fn(b)
		return PandoraAware{}
	})

	assert.Nil(t, app.Start(context.Background()))
	return app
}

func TestConfig(t *testing.T) {

	t.Run("config via env", func(t *testing.T) {
		t.Setenv("GS_SPRING_CONFIG_PROFILES", "dev")
		app := startApplication(t, "testdata/config/", func(ctx Context) {
			assert.Equal(t, ctx.Prop("spring.config.profiles"), "dev")
		})
		defer app.Stop(context.Background())
	})

	t.Run("config via env 2", func(t *testing.T) {
		t.Setenv("GS_SPRING_CONFIG_PROFILES", "dev")
		app := startApplication(t, "testdata/config/", func(ctx Context) {
			assert.Equal(t, ctx.Prop("spring.config.profiles"), "dev")
		})
		defer app.Stop(context.Background())
	})

	t.Run("profile via env&config 2", func(t *testing.T) {
		t.Setenv("GS_SPRING_CONFIG_PROFILES", "dev")
		app := startApplication(t, "testdata/config/", func(ctx Context) {
			assert.Equal(t, ctx.Prop("spring.config.profiles"), "dev")
		})
		defer app.Stop(context.Background())
	})
}

type memResource struct {
	name string
	r    *strings.Reader
}

func (m *memResource) Read(p []byte) (int, error) { return m.r.Read(p) }
func (m *memResource) Close() error               { return nil }
func (m *memResource) Name() string               { return m.name }

type memLocator struct {
	files map[string]string
}

func (l *memLocator) Locate(filename string) ([]Resource, error) {
	if content, ok := l.files[filename]; ok {
		return []Resource{&memResource{name: filename, r: strings.NewReader(content)}}, nil
	}
	return nil, nil
}

type appLifecycleBean struct {
	t      *testing.T
	events *[]string
	name   string
}

func (b *appLifecycleBean) OnAppStart(ctx context.Context) {
	assert.NotNil(b.t, FromContext(ctx))
	*b.events = append(*b.events, "start:"+b.name)
}

func (b *appLifecycleBean) OnAppStop(ctx context.Context) {
	assert.NotNil(b.t, FromContext(ctx))
	*b.events = append(*b.events, "stop:"+b.name)
}

type appCfgSample struct{}

func (c *appCfgSample) NewAppValue() *struct{ V string } {
	return &struct{ V string }{V: "from-cfg"}
}

func TestAppLifecycleAndHelpers(t *testing.T) {
	app := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner())
	assert.Nil(t, app.Property("custom.key", "val"))

	var propSeen string
	app.OnProperty("custom.key", func(v string) {
		propSeen = v
	})

	var events []string
	b1 := &appLifecycleBean{t: t, events: &events, name: "b1"}
	b2 := &appLifecycleBean{t: t, events: &events, name: "b2"}
	app.Object(b1).Name("b1")
	app.Accept(NewBean(b2).Name("b2").DependsOn("b1"))
	app.Configuration(new(appCfgSample))
	app.AllowCircularReferences()

	var goroutineDone atomic.Bool
	app.Go(func(ctx context.Context) {
		<-ctx.Done()
		goroutineDone.Store(true)
	})

	locator := &memLocator{
		files: map[string]string{
			"application.properties": "from.file=yes\n",
		},
	}

	var gotFileProp string
	app.Provide(func(ctx Context) *struct{ OK bool } {
		gotFileProp = ctx.Prop("from.file")
		return &struct{ OK bool }{OK: true}
	})

	assert.Nil(t, app.Start(context.Background(), locator))
	assert.Equal(t, propSeen, "val")
	assert.Equal(t, gotFileProp, "yes")
	assert.Equal(t, events, []string{"start:b1", "start:b2"})

	assert.Nil(t, app.Stop(context.Background()))
	assert.True(t, goroutineDone.Load())
	assert.Equal(t, events, []string{"start:b1", "start:b2", "stop:b2", "stop:b1"})
}

func TestLoggerHelpers(t *testing.T) {
	var buf bytes.Buffer
	SetLogger("gs-test-log", slog.New(slog.NewTextHandler(&buf, nil)))
	l := GetLogger(WithLogName("gs-test-log"))
	assert.NotNil(t, l)
	l.Info("ping")
	assert.True(t, strings.Contains(buf.String(), "ping"))
	assert.Nil(t, GetLogger(WithLogName("gs-missing-log")))
	assert.NotNil(t, GetLogger(nil))
}

func TestAppStopConcurrencyAndErrors(t *testing.T) {
	t.Run("concurrent Stop is idempotent", func(t *testing.T) {
		app := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner())
		var stopCalls atomic.Int32
		app.Object(&stopDeadlineBean{
			onStop: func(ctx context.Context) { stopCalls.Add(1) },
		})
		assert.Nil(t, app.Start(context.Background(), &memLocator{}))

		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				assert.Nil(t, app.Stop(context.Background()))
			}()
		}
		wg.Wait()
		assert.Equal(t, stopCalls.Load(), int32(1))
	})

	t.Run("early refresh error cleans up safely and Stop does not invoke OnAppStop", func(t *testing.T) {
		app := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner())
		var stopped atomic.Bool
		app.Object(&stopDeadlineBean{onStop: func(ctx context.Context) { stopped.Store(true) }})
		app.OnProperty("must.exist", func(v int) {})
		err := app.Start(context.Background(), &memLocator{})
		assert.NotNil(t, err)
		assert.Nil(t, app.Stop(context.Background()))
		assert.False(t, stopped.Load())
	})

	t.Run("Stop respects caller deadline and falls back to spring.app.shutdown-timeout", func(t *testing.T) {
		// 1. Caller passes no deadline -> uses placeholder-resolved spring.app.shutdown-timeout
		app1 := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner())
		_ = app1.Property("custom.timeout", "2s")
		_ = app1.Property("spring.app.shutdown-timeout", "${custom.timeout}")

		var hasDeadline bool
		var gotRemaining time.Duration
		app1.Object(&stopDeadlineBean{
			onStop: func(ctx context.Context) {
				dl, ok := ctx.Deadline()
				hasDeadline = ok
				if ok {
					gotRemaining = time.Until(dl)
				}
			},
		})
		assert.Nil(t, app1.Start(context.Background(), &memLocator{}))
		assert.Nil(t, app1.Stop(nil))
		assert.True(t, hasDeadline)
		assert.True(t, gotRemaining > 0 && gotRemaining <= 2*time.Second)

		// 2. Caller passes explicit deadline -> caller deadline is preserved
		app2 := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner())
		var callerRemaining time.Duration
		app2.Object(&stopDeadlineBean{
			onStop: func(ctx context.Context) {
				dl, ok := ctx.Deadline()
				assert.True(t, ok)
				callerRemaining = time.Until(dl)
			},
		})
		assert.Nil(t, app2.Start(context.Background(), &memLocator{}))
		stopCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		assert.Nil(t, app2.Stop(stopCtx))
		assert.True(t, callerRemaining > 0 && callerRemaining <= 500*time.Millisecond)
	})

	t.Run("App.OnProperty invalid signature panics", func(t *testing.T) {
		app := NewApp()
		assert.Panic(t, func() {
			app.OnProperty("k", "not-a-func")
		}, "fn should be a func")
	})

	t.Run("shutdown timeout invalid duration and unresolved placeholder fallback to default", func(t *testing.T) {
		for _, raw := range []string{"not-a-duration", "${missing.timeout}"} {
			app := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner())
			_ = app.Property("spring.app.shutdown-timeout", raw)
			var remaining time.Duration
			app.Object(&stopDeadlineBean{
				onStop: func(ctx context.Context) {
					dl, ok := ctx.Deadline()
					assert.True(t, ok)
					remaining = time.Until(dl)
				},
			})
			assert.Nil(t, app.Start(context.Background(), &memLocator{}))
			assert.Nil(t, app.Stop(context.Background()))
			assert.True(t, remaining > 10*time.Second && remaining <= defaultShutdownTimeout)
		}
	})

	t.Run("AppConfiguration and FileResourceLocator error paths", func(t *testing.T) {
		newTestApp := func() *App {
			app := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner())
			_ = app.Property("spring.config.profiles", "dev")
			return app
		}

		// Locator returns error on base file
		assert.Error(t, newTestApp().Start(context.Background(), &errLocator{err: errors.New("locate boom")}), "locate boom")

		// Locator returns error on profile file
		assert.Error(t, newTestApp().Start(context.Background(), &errLocator{onlyPrefix: "application-dev", err: errors.New("profile locate boom")}), "profile locate boom")

		// Resource Read returns error
		assert.Error(t, newTestApp().Start(context.Background(), &badReadLocator{}), "resource read boom")

		// Invalid YAML file parse error
		assert.NotNil(t, newTestApp().Start(context.Background(), &memLocator{files: map[string]string{
			"application.yaml": "a: [1, 2",
		}}))

		// Property merge conflict between base and profile config
		assert.Error(t, newTestApp().Start(context.Background(), &memLocator{files: map[string]string{
			"application.properties":     "x=1\n",
			"application-dev.properties": "x.y=2\n",
		}}), "wants other type")

		// Cmd args / env conflict error in Load
		p := conf.New()
		assert.Error(t, loadCmdArgs([]string{"-D", "a[bad]=1"}, p), "invalid key")

		t.Setenv("GS_A", "1")
		t.Setenv("GS_A_B", "2")
		pEnv := conf.New()
		assert.NotNil(t, loadSystemEnv(pEnv))
		assert.NotNil(t, NewAppConfiguration(&memLocator{}).Load(conf.New()))

		// FileResourceLocator open error on invalid path (null byte)
		loc := &FileResourceLocator{ConfigLocations: []string{filepath.Join(t.TempDir(), "\x00bad")}}
		_, err := loc.Locate("application.yaml")
		assert.NotNil(t, err)
	})
}

type errLocator struct {
	onlyPrefix string
	err        error
}

func (l *errLocator) Locate(filename string) ([]Resource, error) {
	if l.onlyPrefix == "" || strings.HasPrefix(filename, l.onlyPrefix) {
		return nil, l.err
	}
	return nil, nil
}

type badReadResource struct{}

func (badReadResource) Read([]byte) (int, error) { return 0, errors.New("resource read boom") }
func (badReadResource) Close() error             { return nil }
func (badReadResource) Name() string             { return "application.properties" }

type badReadLocator struct{}

func (badReadLocator) Locate(filename string) ([]Resource, error) {
	if filename == "application.properties" {
		return []Resource{badReadResource{}}, nil
	}
	return nil, nil
}

type stopDeadlineBean struct {
	onStart func(ctx context.Context)
	onStop  func(ctx context.Context)
}

func (b *stopDeadlineBean) OnAppStart(ctx context.Context) {
	if b.onStart != nil {
		b.onStart(ctx)
	}
}
func (b *stopDeadlineBean) OnAppStop(ctx context.Context) {
	if b.onStop != nil {
		b.onStop(ctx)
	}
}

func TestAppSelfContainedIsolationAndPriority(t *testing.T) {
	t.Run("5-layer config priority and Property drives profiles & locations without Setenv", func(t *testing.T) {
		dir := t.TempDir()
		assert.Nil(t, os.WriteFile(filepath.Join(dir, "application.properties"), []byte(
			"k1=file\nk2=file\nk3=file\nk4=file\nk5=file\n",
		), 0644))
		assert.Nil(t, os.WriteFile(filepath.Join(dir, "application-dev.properties"), []byte(
			"k2=profile\nk3=profile\nk4=profile\nk5=profile\n",
		), 0644))

		app := NewApp(
			WithoutBanner(),
			WithEnv([]string{"GS_K4=env", "GS_K5=env"}),
			WithArgs([]string{"bizapp", "-D", "k5=arg"}),
		)
		assert.Nil(t, app.Property("spring.config.locations", dir))
		assert.Nil(t, app.Property("spring.config.profiles", "dev"))
		assert.Nil(t, app.Property("k3", "prop"))
		assert.Nil(t, app.Property("k4", "prop"))
		assert.Nil(t, app.Property("k5", "prop"))

		assert.Nil(t, app.Start(context.Background()))
		assert.Equal(t, app.Properties().Get("k1"), "file")
		assert.Equal(t, app.Properties().Get("k2"), "profile")
		assert.Equal(t, app.Properties().Get("k3"), "prop")
		assert.Equal(t, app.Properties().Get("k4"), "env")
		assert.Equal(t, app.Properties().Get("k5"), "arg")
		assert.NotNil(t, app.Context())
		assert.NotNil(t, app.Container())

		assert.Nil(t, app.Stop(context.Background()))
	})

	t.Run("two independent Apps run concurrently with isolated env, args, loggers, and lifecycle", func(t *testing.T) {
		type svc struct {
			Logger *Logger `logger:""`
			Name   string  `value:"${service.name}"`
		}

		var bufA, bufB bytes.Buffer
		var muA, muB sync.Mutex
		loggerA := slog.New(slog.NewTextHandler(&syncWriter{mu: &muA, w: &bufA}, nil))
		loggerB := slog.New(slog.NewTextHandler(&syncWriter{mu: &muB, w: &bufB}, nil))

		appA := NewApp(
			WithBanner("APP-A", "https://a.local", "v1"),
			WithResourceLocator(&memLocator{files: map[string]string{"application.properties": "service.name=from-file-a\n"}}),
			WithoutSystemEnv(),
			WithArgs([]string{"appA", "-Dservice.name=svc-A"}),
			WithLogger("logA", loggerA, true),
		)
		svcA := new(svc)
		appA.Use(func(c Container) { c.Object(svcA) })

		appB := NewApp(
			WithoutBanner(),
			WithResourceLocator(&memLocator{files: map[string]string{"application.properties": "service.name=from-file-b\n"}}),
			WithEnv([]string{"GS_SERVICE_NAME=svc-B"}),
			WithoutCmdArgs(),
		)
		appB.SetLogger("logB", loggerB, true)
		svcB := new(svc)
		appB.Use(func(c Container) { c.Object(svcB) })

		assert.Nil(t, appA.Start(context.Background()))
		assert.Nil(t, appB.Start(context.Background()))

		assert.Equal(t, svcA.Name, "svc-A")
		assert.Equal(t, svcB.Name, "svc-B")
		assert.NotNil(t, appA.GetLogger(WithLogName("logA")))
		assert.NotNil(t, appB.GetLogger(WithLogName("logB")))
		assert.Nil(t, appA.GetLogger(WithLogName("logB")))
		assert.Nil(t, appB.GetLogger(WithLogName("logA")))
		assert.NotNil(t, appA.GetLogger(WithLogName("go-spring")))
		assert.NotNil(t, appA.GetLogger(nil))

		svcA.Logger.Info("only-in-A")
		svcB.Logger.Info("only-in-B")

		// Stopping appA must not stop appB.
		assert.Nil(t, appA.Stop(context.Background()))
		assert.Nil(t, appB.Context().Err())

		assert.Nil(t, appB.Stop(context.Background()))
		assert.NotNil(t, appB.Context().Err())

		muA.Lock()
		outA := bufA.String()
		muA.Unlock()
		muB.Lock()
		outB := bufB.String()
		muB.Unlock()

		assert.True(t, strings.Contains(outA, "only-in-A"))
		assert.False(t, strings.Contains(outA, "only-in-B"))
		assert.True(t, strings.Contains(outB, "only-in-B"))
		assert.False(t, strings.Contains(outB, "only-in-A"))
	})

	t.Run("Start guards re-entry, nil ctx, pre-canceled ctx, and cleans up Go goroutines", func(t *testing.T) {
		canceledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		goExited1 := make(chan struct{})
		app1 := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner())
		app1.Go(func(ctx context.Context) {
			<-ctx.Done()
			close(goExited1)
		})
		assert.Error(t, app1.Start(canceledCtx), "context canceled")
		assert.Error(t, app1.Start(context.Background()), "app already started")
		select {
		case <-goExited1:
		default:
			t.Fatal("expected app.Go goroutine to exit when Start receives canceled ctx")
		}

		// LoadProps error also closes container and exits pre-started Go goroutines.
		goExited2 := make(chan struct{})
		appErr := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner(), WithResourceLocator(&errLocator{err: errors.New("load fail")}))
		appErr.Go(func(ctx context.Context) {
			<-ctx.Done()
			close(goExited2)
		})
		assert.Error(t, appErr.Start(context.Background()), "load fail")
		select {
		case <-goExited2:
		default:
			t.Fatal("expected app.Go goroutine to exit when LoadProps fails")
		}

		// Use and Property after Start are rejected.
		assert.Error(t, app1.Property("late", "v"), "should call before Start")
		assert.Panic(t, func() { app1.Use(func(c Container) {}) }, "should call before Start")

		// nil ctx works cleanly
		app2 := NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner(), WithResourceLocator(&memLocator{}))
		assert.Nil(t, app2.Start(nil))
		assert.Nil(t, app2.Stop(nil))
	})

	t.Run("SetLogger empty name updates primary logger, nil logger ignored, empty banner returns empty", func(t *testing.T) {
		var buf bytes.Buffer
		var mu sync.Mutex
		l := slog.New(slog.NewTextHandler(&syncWriter{mu: &mu, w: &buf}, nil))

		app := NewApp(
			WithBanner("", "", ""),
			WithEnv(nil),
			WithArgs(nil),
			WithResourceLocator(&memLocator{}),
			WithLogger("", l),
			WithLogger("nil-ignored", nil, true),
		)
		assert.Equal(t, app.getBanner(), "")
		app.SetLogger("nil-ignored2", nil, true)

		assert.Nil(t, app.Start(context.Background()))
		assert.Nil(t, app.Stop(context.Background()))

		mu.Lock()
		logged := buf.String()
		mu.Unlock()
		assert.True(t, strings.Contains(logged, "application started successfully"))
		assert.True(t, strings.Contains(logged, "application exited"))
	})

	t.Run("AppConfiguration.Load success and nil props guard", func(t *testing.T) {
		cfg := NewAppConfiguration(&memLocator{files: map[string]string{
			"application.properties": "a=from-file\nb=from-file\n",
		}})
		cfg.envSource = func() []string { return []string{"GS_B=from-env"} }
		cfg.argsSource = nil

		assert.Error(t, cfg.Load(nil), "props cannot be nil")

		p := conf.New()
		assert.Nil(t, p.Set("c", "from-prop"))
		assert.Nil(t, cfg.Load(p))
		assert.Equal(t, p.Get("a"), "from-file")
		assert.Equal(t, p.Get("b"), "from-env")
		assert.Equal(t, p.Get("c"), "from-prop")
	})

	t.Run("AppConfiguration LoadProps conflict error between file and override", func(t *testing.T) {
		app := NewApp(
			WithoutBanner(),
			WithoutSystemEnv(),
			WithoutCmdArgs(),
			WithResourceLocator(&memLocator{files: map[string]string{
				"application.properties": "a=1\n",
			}}),
		)
		assert.Nil(t, app.Property("a.b", "2"))
		err := app.Start(context.Background())
		assert.Error(t, err, "wants other type")
	})

	t.Run("App Start after Stop and ctx canceled mid-start", func(t *testing.T) {
		app1 := NewApp(WithoutBanner(), WithoutSystemEnv(), WithoutCmdArgs(), WithResourceLocator(&memLocator{}))
		assert.Nil(t, app1.Stop(context.Background()))
		assert.Error(t, app1.Start(context.Background()), "app already stopped")

		// Cancel ctx during Refresh -> should roll back and skip OnAppStart.
		ctx, cancel := context.WithCancel(context.Background())
		var started, destroyed atomic.Bool
		app2 := NewApp(WithoutBanner(), WithoutSystemEnv(), WithoutCmdArgs(), WithResourceLocator(&memLocator{}))
		app2.Object(&stopDeadlineBean{
			onStart: func(ctx context.Context) { started.Store(true) },
		}).Init(func(b *stopDeadlineBean) {
			cancel()
		}).Destroy(func(b *stopDeadlineBean) {
			destroyed.Store(true)
		})
		err := app2.Start(ctx)
		assert.True(t, errors.Is(err, context.Canceled))
		assert.False(t, started.Load())
		assert.True(t, destroyed.Load())

		// Cancel ctx during LoadProps -> should return context.Canceled cleanly.
		ctx3, cancel3 := context.WithCancel(context.Background())
		app3 := NewApp(WithoutBanner(), WithoutSystemEnv(), WithoutCmdArgs(), WithResourceLocator(&cancelOnLocate{cancel: cancel3}))
		err = app3.Start(ctx3)
		assert.True(t, errors.Is(err, context.Canceled))
	})

	t.Run("value-type ResourceLocator and resource close on partial load error", func(t *testing.T) {
		app := NewApp(WithoutBanner(), WithoutSystemEnv(), WithoutCmdArgs(), WithResourceLocator(valueLocator{}))
		assert.Nil(t, app.Start(context.Background()))
		assert.Nil(t, app.Stop(context.Background()))

		var closed atomic.Bool
		loc := &partialErrorLocator{closed: &closed}
		cfg := NewAppConfiguration(loc)
		cfg.envSource = nil
		cfg.argsSource = nil
		_, err := cfg.LoadProps(conf.New())
		assert.Error(t, err, "locate boom")
		assert.True(t, closed.Load())
	})

	t.Run("YAML empty section switches match cond.OnProperty across merged profiles", func(t *testing.T) {
		dir := t.TempDir()
		baseYAML := `
middlewares:
  prometheus:
  validator:
    # all child keys commented out
  overload-shedder:
    cpu-threshold: 85
port: null
limit: ""
`
		profileYAML := `
pusher:
ranking:
middlewares:
  prometheus:
    path: /metrics
  overload-shedder:
`
		assert.Nil(t, os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(baseYAML), 0o600))
		assert.Nil(t, os.WriteFile(filepath.Join(dir, "application-bizapp.yaml"), []byte(profileYAML), 0o600))

		app := NewApp(WithoutBanner(), WithoutSystemEnv(), WithoutCmdArgs())
		assert.Nil(t, app.Property("spring.config.locations", dir))
		assert.Nil(t, app.Property("spring.config.profiles", "bizapp"))

		type switchHolder struct {
			Prom    *struct{ Path string } `autowire:"prom?"`
			Val     *struct{ On bool }     `autowire:"val?"`
			Pusher  *struct{}              `autowire:"pusher?"`
			Ranking *struct{}              `autowire:"ranking?"`
			Missing *struct{}              `autowire:"missing?"`
			Port    int                    `value:"${port:=8080}"`
			Limit   string                 `value:"${limit:=512MiB}"`
			CPU     int                    `value:"${middlewares.overload-shedder.cpu-threshold}"`
		}
		h := &switchHolder{}
		app.Object(h)
		app.Provide(func(path string) *struct{ Path string } { return &struct{ Path string }{Path: path} }, "${middlewares.prometheus.path:=/default}").
			Name("prom").On(cond.OnProperty("middlewares.prometheus"))
		app.Object(&struct{ On bool }{On: true}).
			Name("val").On(cond.OnProperty("middlewares.validator"))
		app.Object(&struct{}{}).
			Name("pusher").On(cond.OnProperty("pusher"))
		app.Object(&struct{}{}).
			Name("ranking").On(cond.OnProperty("ranking"))
		app.Object(&struct{}{}).
			Name("missing").On(cond.OnProperty("not-configured"))

		assert.Nil(t, app.Start(context.Background()))
		defer func() { _ = app.Stop(context.Background()) }()

		assert.NotNil(t, h.Prom)
		assert.Equal(t, h.Prom.Path, "/metrics")
		assert.NotNil(t, h.Val)
		assert.NotNil(t, h.Pusher)
		assert.NotNil(t, h.Ranking)
		assert.Nil(t, h.Missing)
		assert.Equal(t, h.Port, 8080)
		assert.Equal(t, h.Limit, "")
		assert.Equal(t, h.CPU, 85)
	})
}

type cancelOnLocate struct {
	cancel context.CancelFunc
}

func (c *cancelOnLocate) Locate(filename string) ([]Resource, error) {
	c.cancel()
	return nil, nil
}

type valueLocator struct{}

func (valueLocator) Locate(string) ([]Resource, error) { return nil, nil }

type trackCloseResource struct {
	*strings.Reader
	name   string
	closed *atomic.Bool
}

func (r *trackCloseResource) Name() string { return r.name }
func (r *trackCloseResource) Close() error {
	r.closed.Store(true)
	return nil
}

type partialErrorLocator struct {
	calls  int
	closed *atomic.Bool
}

func (p *partialErrorLocator) Locate(filename string) ([]Resource, error) {
	p.calls++
	if p.calls == 1 {
		return []Resource{&trackCloseResource{
			Reader: strings.NewReader("k=v\n"),
			name:   filename,
			closed: p.closed,
		}}, nil
	}
	return nil, errors.New("locate boom")
}

type syncWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}
