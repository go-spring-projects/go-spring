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
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"go-spring.dev/spring/conf"
	"go-spring.dev/spring/gs/arg"
	"go-spring.dev/spring/internal/utils"
)

const defaultShutdownTimeout = 30 * time.Second

type shutdownKey struct{}

type shutdownFuncs struct {
	shutdown    func(msg ...string)
	shutdownErr func(err error, msg ...string)
}

func withShutdown(parent context.Context, fns shutdownFuncs) context.Context {
	return context.WithValue(parent, shutdownKey{}, fns)
}

// ShutdownContext triggers graceful shutdown of the App associated with ctx,
// falling back to the global boot app if none is attached.
func ShutdownContext(ctx context.Context, msg ...string) {
	if ctx != nil {
		if fns, ok := ctx.Value(shutdownKey{}).(shutdownFuncs); ok && fns.shutdown != nil {
			fns.shutdown(msg...)
			return
		}
	}
	Shutdown(msg...)
}

// ShutdownError triggers graceful shutdown of the App associated with ctx and
// causes App.Run() to return err after shutdown completes.
func ShutdownError(ctx context.Context, err error, msg ...string) {
	if ctx != nil {
		if fns, ok := ctx.Value(shutdownKey{}).(shutdownFuncs); ok && fns.shutdownErr != nil {
			fns.shutdownErr(err, msg...)
			return
		}
	}
	bootApp.shutdownWithError(err, msg...)
}

// AppEvent start and stop events
type AppEvent interface {
	OnAppStart(ctx context.Context)
	OnAppStop(ctx context.Context)
}

// App Ioc App
type App struct {
	props     *conf.Properties
	container *container
	exitChan  chan struct{}
	exitOnce  sync.Once
	exitErr   atomic.Pointer[error]
}

// NewApp make a new App
func NewApp() *App {
	props := conf.New()
	return &App{
		props:     props,
		container: NewContainer(props).(*container),
		exitChan:  make(chan struct{}),
	}
}

// Run start app.
func (app *App) Run(resourceLocator ...ResourceLocator) error {
	var locator ResourceLocator = new(FileResourceLocator)
	if len(resourceLocator) > 0 && resourceLocator[0] != nil {
		locator = resourceLocator[0]
	}

	return app.run(locator)
}

func (app *App) run(resourceLocator ResourceLocator) error {

	// load resource configuration.
	if err := NewAppConfiguration(resourceLocator).Load(app.props); nil != err {
		return err
	}

	// print spring banner in console.
	app.printBanner(app.props)

	// Refresh the container's beans.
	if err := app.container.Refresh(); err != nil {
		app.container.Close()
		return err
	}

	var logger = GetLogger()

	// post OnAppStart event.
	app.onAppStart(app.container)

	logger.Info("application started successfully")

	// Responding to the Ctrl+C and kill commands in the console.
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
		defer signal.Stop(ch)
		select {
		case sig := <-ch:
			app.Shutdown("received signal: " + sig.String())
		case <-app.exitChan:
		}
	}()

	<-app.exitChan

	// post OnAppStop event.
	app.onAppStop(app.container)

	// close container.
	app.container.Close()

	logger.Info("application exited")

	if errPtr := app.exitErr.Load(); errPtr != nil {
		return *errPtr
	}
	return nil
}

func (app *App) shutdownCallbacks() shutdownFuncs {
	return shutdownFuncs{
		shutdown:    app.Shutdown,
		shutdownErr: app.shutdownWithError,
	}
}

func (app *App) onAppStart(ctx Context) {
	gsCtx := withShutdown(WithContext(ctx.Context(), ctx), app.shutdownCallbacks())
	for _, bean := range app.container.Dependencies(true) {
		x := bean.Value().Interface()

		if ae, ok := x.(AppEvent); ok {
			ae.OnAppStart(gsCtx)
		}
	}
}

func (app *App) shutdownTimeout() time.Duration {
	if raw, ok := app.container.properties.Lookup("spring.app.shutdown-timeout"); ok {
		resolved, err := app.container.properties.Resolve(raw)
		if err != nil {
			if logger := app.container.getLogger(); logger != nil {
				logger.Warn("invalid spring.app.shutdown-timeout, using default", slog.String("raw", raw), slog.Any("err", err))
			}
			return defaultShutdownTimeout
		}
		if resolved != "" {
			d, err := time.ParseDuration(resolved)
			if err == nil && d > 0 {
				return d
			}
			if logger := app.container.getLogger(); logger != nil {
				logger.Warn("invalid spring.app.shutdown-timeout, using default", slog.String("value", resolved), slog.Any("err", err))
			}
		}
	}
	return defaultShutdownTimeout
}

func (app *App) onAppStop(ctx Context) {
	stopCtx, cancel := context.WithTimeout(context.Background(), app.shutdownTimeout())
	defer cancel()
	gsCtx := withShutdown(WithContext(stopCtx, ctx), app.shutdownCallbacks())
	for _, bean := range app.container.Dependencies(false) {
		x := bean.Value().Interface()

		if ae, ok := x.(AppEvent); ok {
			ae.OnAppStop(gsCtx)
		}
	}
}

func (app *App) getBanner(p *conf.Properties) string {
	var maxPadding = 0
	if lines := strings.Split(Banner, "\n"); len(lines) > 0 {
		for _, line := range lines {
			if lineChars := utf8.RuneCountInString(line); lineChars > maxPadding {
				maxPadding = lineChars
			}
		}
	}

	var splitter = strings.Repeat("-", maxPadding)

	var sb strings.Builder
	sb.WriteString(Banner)

	for _, info := range []string{Website, Version} {
		if len(info) > 0 {
			sb.WriteString("\n")
			if chars := utf8.RuneCountInString(info); maxPadding > chars {
				sb.WriteString(strings.Repeat(" ", maxPadding-chars))
			}
			sb.WriteString(info)
		}
	}
	sb.WriteString("\n")
	sb.WriteString(splitter)
	return sb.String()
}

// printBanner print banner to console.
func (app *App) printBanner(p *conf.Properties) {
	if showBanner, _ := strconv.ParseBool(p.Get("spring.config.banner", conf.Def("true"))); showBanner {
		if banner := app.getBanner(p); len(banner) > 0 {
			fmt.Println(banner)
		}
	}
}

// Shutdown close application.
func (app *App) Shutdown(msg ...string) {
	app.shutdownWithError(nil, msg...)
}

func (app *App) shutdownWithError(err error, msg ...string) {
	app.exitOnce.Do(func() {
		if err != nil {
			app.exitErr.Store(&err)
		}
		var logger = GetLogger()
		if logger != nil {
			logger.Info(fmt.Sprintf("program will exit %s", strings.Join(msg, ", ")))
		}
		close(app.exitChan)
	})
}

// OnProperty binding a callback when the property key loaded.
func (app *App) OnProperty(key string, fn interface{}) {
	err := app.container.OnProperty(key, fn)
	utils.Panic(err).When(err != nil)
}

// Property set property key/value
func (app *App) Property(key string, value interface{}) error {
	return app.container.Property(key, value)
}

// Accept register bean to Ioc container.
func (app *App) Accept(b *BeanDefinition) *BeanDefinition {
	return app.container.Accept(b)
}

// Object register object bean to Ioc container.
func (app *App) Object(i interface{}) *BeanDefinition {
	return app.container.Accept(NewBean(reflect.ValueOf(i)).Caller(2))
}

// Provide register method bean to Ioc container.
func (app *App) Provide(ctor interface{}, args ...arg.Arg) *BeanDefinition {
	return app.container.Accept(NewBean(ctor, args...).Caller(2))
}

// Configuration scan that the object `i` has `NewXXX` methods to Ioc container.
func (app *App) Configuration(i interface{}) *BeanDefinition {
	bd, ok := i.(*BeanDefinition)
	if !ok {
		bd = NewBean(i).Caller(2)
	}
	return app.container.Configuration(bd)
}

// AllowCircularReferences enable circular-references.
func (app *App) AllowCircularReferences() {
	app.container.AllowCircularReferences()
}

// Go start a goroutine managed by the IoC container.
func (app *App) Go(fn func(ctx context.Context)) {
	app.container.Go(fn)
}
