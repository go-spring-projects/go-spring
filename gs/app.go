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
	"errors"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"go-spring.dev/spring/conf"
	"go-spring.dev/spring/dync"
	"go-spring.dev/spring/gs/arg"
	"go-spring.dev/spring/internal/utils"
)

const defaultShutdownTimeout = 30 * time.Second

// AppEvent start and stop events
type AppEvent interface {
	OnAppStart(ctx context.Context)
	OnAppStop(ctx context.Context)
}

// Module registers beans, configurations, or callbacks onto an App's Container.
type Module func(c Container)

type appBanner struct {
	text     string
	website  string
	version  string
	disabled bool
	custom   bool
}

type appOptions struct {
	resourceLocator ResourceLocator
	envSource       func() []string
	argsSource      func() []string
	banner          appBanner
	loggers         []struct {
		name    string
		logger  *Logger
		primary bool
	}
}

// AppOption customizes an independent App instance.
type AppOption func(*appOptions)

// WithResourceLocator sets the default ResourceLocator for the App.
func WithResourceLocator(locator ResourceLocator) AppOption {
	return func(o *appOptions) {
		o.resourceLocator = locator
	}
}

// WithEnv configures the App to load GS_* environment variables from the given slice.
func WithEnv(environ []string) AppOption {
	copied := append([]string(nil), environ...)
	return func(o *appOptions) {
		o.envSource = func() []string { return copied }
	}
}

// WithoutSystemEnv disables loading GS_* environment variables from the process environment.
func WithoutSystemEnv() AppOption {
	return func(o *appOptions) {
		o.envSource = nil
	}
}

// WithArgs configures the App to parse -D flags from the given argument slice.
func WithArgs(args []string) AppOption {
	copied := append([]string(nil), args...)
	return func(o *appOptions) {
		o.argsSource = func() []string { return copied }
	}
}

// WithoutCmdArgs disables parsing -D flags from os.Args.
func WithoutCmdArgs() AppOption {
	return func(o *appOptions) {
		o.argsSource = nil
	}
}

// WithBanner customizes the startup banner, website, and version for this App instance.
func WithBanner(banner, website, version string) AppOption {
	return func(o *appOptions) {
		o.banner = appBanner{
			text:    banner,
			website: website,
			version: version,
			custom:  true,
		}
	}
}

// WithoutBanner disables printing the startup banner for this App instance.
func WithoutBanner() AppOption {
	return func(o *appOptions) {
		o.banner.disabled = true
	}
}

// WithLogger registers an instance-scoped logger on this App.
func WithLogger(name string, logger *Logger, primary ...bool) AppOption {
	isPrimary := len(primary) > 0 && primary[0]
	return func(o *appOptions) {
		o.loggers = append(o.loggers, struct {
			name    string
			logger  *Logger
			primary bool
		}{name: name, logger: logger, primary: isPrimary})
	}
}

// App is a self-contained, non-blocking IoC application runtime.
// Callers control its lifecycle explicitly via Start(ctx) and Stop(ctx).
// For an out-of-the-box blocking entrypoint with OS signal handling, use gs.Run().
type App struct {
	mu        sync.Mutex
	container *container
	options   appOptions
	started   atomic.Bool
	running   bool
	stopped   bool
	stopOnce  sync.Once
}

// NewApp creates an independent App instance.
func NewApp(opts ...AppOption) *App {
	options := appOptions{
		envSource:  os.Environ,
		argsSource: func() []string { return os.Args },
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	c := NewContainer(conf.New()).(*container)
	for _, l := range options.loggers {
		c.setNamedLogger(l.name, l.logger, l.primary)
	}

	return &App{
		container: c,
		options:   options,
	}
}

// Context returns the lifecycle context of the App's IoC container.
func (app *App) Context() context.Context {
	return app.container.Context()
}

// Container returns the underlying IoC Container.
func (app *App) Container() Container {
	return app.container
}

// Properties returns the dynamic properties managed by this App.
func (app *App) Properties() *dync.Properties {
	return app.container.Properties()
}

// Use applies one or more Modules onto this App's Container.
// Must be called before Start.
func (app *App) Use(modules ...Module) *App {
	if app.started.Load() {
		panic(errors.New("should call before Start"))
	}
	for _, m := range modules {
		if m != nil {
			m(app.container)
		}
	}
	return app
}

// SetLogger registers a named logger scoped to this App instance.
func (app *App) SetLogger(loggerName string, logger *Logger, primary ...bool) {
	app.container.setNamedLogger(loggerName, logger, primary...)
}

// GetLogger returns a logger from this App's scope, falling back to the global logger registry.
func (app *App) GetLogger(getOptions ...GetLogOption) *Logger {
	options := &logOptions{}
	for _, fn := range getOptions {
		if fn != nil {
			fn(options)
		}
	}
	return app.container.lookupLogger(options.loggerName)
}

// Start loads configuration, refreshes the IoC container, and dispatches
// AppEvent.OnAppStart hooks. It is non-blocking and returns immediately once
// the application is ready. On any failure it cleans up initialized resources.
func (app *App) Start(ctx context.Context, resourceLocator ...ResourceLocator) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !app.started.CompareAndSwap(false, true) {
		return errors.New("app already started")
	}

	app.mu.Lock()
	defer app.mu.Unlock()

	if app.stopped {
		return errors.New("app already stopped")
	}

	if err := ctx.Err(); err != nil {
		app.container.Close()
		return err
	}

	var locator ResourceLocator = new(FileResourceLocator)
	if app.options.resourceLocator != nil {
		locator = app.options.resourceLocator
	}
	if len(resourceLocator) > 0 && resourceLocator[0] != nil {
		locator = resourceLocator[0]
	}

	appCfg := &AppConfiguration{
		resourceLocator: locator,
		envSource:       app.options.envSource,
		argsSource:      app.options.argsSource,
	}

	// load resource configuration with 5-layer priority.
	merged, err := appCfg.LoadProps(app.container.props)
	if err != nil {
		app.container.Close()
		return err
	}
	if err := ctx.Err(); err != nil {
		app.container.Close()
		return err
	}
	app.container.setProps(merged)

	// print spring banner in console.
	app.printBanner(merged)

	// Refresh the container's beans (automatically rolls back initialized beans on error).
	if err := app.container.Refresh(); err != nil {
		app.container.Close()
		return err
	}
	if err := ctx.Err(); err != nil {
		app.container.Close()
		return err
	}

	// post OnAppStart event.
	app.onAppStart(app.container)
	app.running = true

	if logger := app.container.getLogger(); logger != nil {
		logger.Info("application started successfully")
	}
	return nil
}

// Stop gracefully shuts down the application: it dispatches AppEvent.OnAppStop
// in reverse dependency order and closes the IoC container. If ctx has no
// deadline, spring.app.shutdown-timeout (default 30s) is applied automatically.
// Stop is idempotent and safe to call multiple times.
func (app *App) Stop(ctx context.Context) error {
	app.stopOnce.Do(func() {
		app.mu.Lock()
		app.stopped = true
		wasRunning := app.running
		app.running = false
		app.mu.Unlock()

		if wasRunning {
			if ctx == nil {
				ctx = context.Background()
			}
			stopCtx := ctx
			var cancel context.CancelFunc
			if _, hasDeadline := ctx.Deadline(); !hasDeadline {
				stopCtx, cancel = context.WithTimeout(ctx, app.shutdownTimeout())
				defer cancel()
			}
			app.onAppStop(stopCtx, app.container)
		}

		app.container.Close()

		if wasRunning {
			if logger := app.container.getLogger(); logger != nil {
				logger.Info("application exited")
			}
		}
	})
	return nil
}

func (app *App) onAppStart(ctx Context) {
	gsCtx := WithContext(ctx.Context(), ctx)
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

func (app *App) onAppStop(stopCtx context.Context, ctx Context) {
	gsCtx := WithContext(stopCtx, ctx)
	for _, bean := range app.container.Dependencies(false) {
		x := bean.Value().Interface()

		if ae, ok := x.(AppEvent); ok {
			ae.OnAppStop(gsCtx)
		}
	}
}

func (app *App) getBanner() string {
	text, website, version := Banner, Website, Version
	if app.options.banner.custom {
		text = app.options.banner.text
		website = app.options.banner.website
		version = app.options.banner.version
	}
	if text == "" && website == "" && version == "" {
		return ""
	}

	var maxPadding = 0
	if lines := strings.Split(text, "\n"); len(lines) > 0 {
		for _, line := range lines {
			if lineChars := utf8.RuneCountInString(line); lineChars > maxPadding {
				maxPadding = lineChars
			}
		}
	}

	var splitter = strings.Repeat("-", maxPadding)

	var sb strings.Builder
	sb.WriteString(text)

	for _, info := range []string{website, version} {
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
	if app.options.banner.disabled {
		return
	}
	if showBanner, _ := strconv.ParseBool(p.Get("spring.config.banner", conf.Def("true"))); showBanner {
		if banner := app.getBanner(); len(banner) > 0 {
			fmt.Println(banner)
		}
	}
}

// OnProperty binding a callback when the property key loaded.
func (app *App) OnProperty(key string, fn any) {
	err := app.container.OnProperty(key, fn)
	utils.Panic(err).When(err != nil)
}

// Property set property key/value. Must be called before Start.
func (app *App) Property(key string, value any) error {
	if app.started.Load() {
		return errors.New("should call before Start")
	}
	return app.container.Property(key, value)
}

// Accept register bean to Ioc container.
func (app *App) Accept(b *BeanDefinition) *BeanDefinition {
	return app.container.Accept(b)
}

// Object register object bean to Ioc container.
func (app *App) Object(i any) *BeanDefinition {
	return app.container.Accept(NewBean(reflect.ValueOf(i)).Caller(2))
}

// Provide register method bean to Ioc container.
func (app *App) Provide(ctor any, args ...arg.Arg) *BeanDefinition {
	return app.container.Accept(NewBean(ctor, args...).Caller(2))
}

// Configuration scan that the object `i` has `NewXXX` methods to Ioc container.
func (app *App) Configuration(i any) *BeanDefinition {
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
