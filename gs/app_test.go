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
	"go-spring.dev/spring/internal/utils/assert"
)

func startApplication(cfgLocation string, fn func(Context)) *App {

	app := NewApp()
	Setenv("GS_SPRING_CONFIG_BANNER", "true")
	Setenv("GS_SPRING_CONFIG_LOCATIONS", cfgLocation)

	type PandoraAware struct{}
	app.Provide(func(b Context) PandoraAware {
		fn(b)
		return PandoraAware{}
	})

	go func() {
		if err := app.Run(); err != nil {
			panic(err)
		}
	}()

	time.Sleep(100 * time.Millisecond)
	return app
}

func TestConfig(t *testing.T) {

	t.Run("config via env", func(t *testing.T) {
		os.Clearenv()
		Setenv("GS_SPRING_CONFIG_PROFILES", "dev")
		app := startApplication("testdata/config/", func(ctx Context) {
			assert.Equal(t, ctx.Prop("spring.config.profiles"), "dev")
		})
		defer app.Shutdown("run test end")
	})

	t.Run("config via env 2", func(t *testing.T) {
		os.Clearenv()
		Setenv("GS_SPRING_CONFIG_PROFILES", "dev")
		app := startApplication("testdata/config/", func(ctx Context) {
			assert.Equal(t, ctx.Prop("spring.config.profiles"), "dev")
		})
		defer app.Shutdown("run test end")
	})

	t.Run("profile via env&config 2", func(t *testing.T) {
		os.Clearenv()
		Setenv("GS_SPRING_CONFIG_PROFILES", "dev")
		app := startApplication("testdata/config/", func(ctx Context) {
			assert.Equal(t, ctx.Prop("spring.config.profiles"), "dev")
			//keys := ctx.Properties().Keys()
			//sort.Strings(keys)
			//for _, k := range keys {
			//	fmt.Println(k, "=", ctx.Prop(k))
			//}
		})
		defer app.Shutdown("run test end")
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
	t       *testing.T
	events  *[]string
	name    string
	started chan struct{}
}

func (b *appLifecycleBean) OnAppStart(ctx context.Context) {
	assert.NotNil(b.t, FromContext(ctx))
	*b.events = append(*b.events, "start:"+b.name)
	if b.started != nil {
		close(b.started)
	}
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
	t.Setenv("GS_SPRING_CONFIG_PROFILES", "")
	t.Setenv("GS_SPRING_CONFIG_BANNER", "false")

	app := NewApp()
	assert.Nil(t, app.Property("custom.key", "val"))

	var propSeen string
	app.OnProperty("custom.key", func(v string) {
		propSeen = v
	})

	started := make(chan struct{})
	var events []string
	b1 := &appLifecycleBean{t: t, events: &events, name: "b1"}
	b2 := &appLifecycleBean{t: t, events: &events, name: "b2", started: started}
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

	done := make(chan error, 1)
	go func() {
		done <- app.Run(locator)
	}()

	<-started
	app.Shutdown("normal stop")

	assert.Nil(t, <-done)
	assert.Equal(t, propSeen, "val")
	assert.Equal(t, gotFileProp, "yes")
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
}

func TestAppConcurrentShutdownAndEarlyRefreshFail(t *testing.T) {
	t.Run("concurrent shutdown is safe", func(t *testing.T) {
		t.Setenv("GS_SPRING_CONFIG_PROFILES", "")
		t.Setenv("GS_SPRING_CONFIG_BANNER", "false")

		app := NewApp()
		started := make(chan struct{})
		app.Object(&stopDeadlineBean{
			onStart: func(ctx context.Context) { close(started) },
			onStop:  func(ctx context.Context) {},
		})
		done := make(chan error, 1)
		go func() {
			done <- app.Run(&memLocator{})
		}()
		<-started

		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				app.Shutdown("concurrent")
			}()
		}
		wg.Wait()
		assert.Nil(t, <-done)
	})

	t.Run("early refresh error calls Close safely", func(t *testing.T) {
		t.Setenv("GS_SPRING_CONFIG_PROFILES", "")
		t.Setenv("GS_SPRING_CONFIG_BANNER", "false")

		app := NewApp()
		app.OnProperty("must.exist", func(v int) {})
		err := app.Run(&memLocator{})
		assert.NotNil(t, err)
	})

	t.Run("shutdown timeout supports placeholder and propagates deadline to OnAppStop", func(t *testing.T) {
		t.Setenv("GS_SPRING_CONFIG_PROFILES", "")
		t.Setenv("GS_SPRING_CONFIG_BANNER", "false")

		app := NewApp()
		_ = app.Property("custom.timeout", "2s")
		_ = app.Property("spring.app.shutdown-timeout", "${custom.timeout}")

		started := make(chan struct{})
		var hasDeadline bool
		var gotRemaining time.Duration
		app.Object(&stopDeadlineBean{
			onStart: func(ctx context.Context) { close(started) },
			onStop: func(ctx context.Context) {
				dl, ok := ctx.Deadline()
				hasDeadline = ok
				if ok {
					gotRemaining = time.Until(dl)
				}
			},
		})

		done := make(chan error, 1)
		go func() {
			done <- app.Run(&memLocator{})
		}()
		<-started
		app.Shutdown("check deadline")
		assert.Nil(t, <-done)
		assert.True(t, hasDeadline)
		assert.True(t, gotRemaining > 0 && gotRemaining <= 2*time.Second)
	})

	t.Run("App.OnProperty invalid signature panics", func(t *testing.T) {
		app := NewApp()
		assert.Panic(t, func() {
			app.OnProperty("k", "not-a-func")
		}, "fn should be a func")
	})

	t.Run("shutdown timeout invalid duration and unresolved placeholder fallback to default", func(t *testing.T) {
		t.Setenv("GS_SPRING_CONFIG_PROFILES", "")
		t.Setenv("GS_SPRING_CONFIG_BANNER", "false")

		for _, raw := range []string{"not-a-duration", "${missing.timeout}"} {
			app := NewApp()
			_ = app.Property("spring.app.shutdown-timeout", raw)
			started := make(chan struct{})
			var remaining time.Duration
			app.Object(&stopDeadlineBean{
				onStart: func(ctx context.Context) { close(started) },
				onStop: func(ctx context.Context) {
					dl, ok := ctx.Deadline()
					assert.True(t, ok)
					remaining = time.Until(dl)
				},
			})
			done := make(chan error, 1)
			go func() { done <- app.Run(&memLocator{}) }()
			<-started
			app.Shutdown("check fallback")
			assert.Nil(t, <-done)
			assert.True(t, remaining > 10*time.Second && remaining <= defaultShutdownTimeout)
		}
	})

	t.Run("AppConfiguration and FileResourceLocator error paths", func(t *testing.T) {
		t.Setenv("GS_SPRING_CONFIG_PROFILES", "dev")
		t.Setenv("GS_SPRING_CONFIG_BANNER", "false")

		// Locator returns error on base file
		app1 := NewApp()
		err := app1.Run(&errLocator{err: errors.New("locate boom")})
		assert.Error(t, err, "locate boom")

		// Locator returns error on profile file
		app2 := NewApp()
		err = app2.Run(&errLocator{onlyPrefix: "application-dev", err: errors.New("profile locate boom")})
		assert.Error(t, err, "profile locate boom")

		// Resource Read returns error
		app3 := NewApp()
		err = app3.Run(&badReadLocator{})
		assert.Error(t, err, "resource read boom")

		// Invalid YAML file parse error
		app4 := NewApp()
		err = app4.Run(&memLocator{files: map[string]string{
			"application.yaml": "a: [1, 2",
		}})
		assert.NotNil(t, err)

		// Property merge conflict between base and profile config
		app5 := NewApp()
		err = app5.Run(&memLocator{files: map[string]string{
			"application.properties":     "x=1\n",
			"application-dev.properties": "x.y=2\n",
		}})
		assert.Error(t, err, "wants other type")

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
		_, err = loc.Locate("application.yaml")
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
