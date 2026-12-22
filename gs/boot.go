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
	"os"
	"os/signal"
	"reflect"
	"strings"
	"sync"
	"syscall"

	"go-spring.dev/spring/dync"
	"go-spring.dev/spring/gs/arg"
	"go-spring.dev/spring/internal/utils"
)

type bootState struct {
	app       *App
	readyChan chan struct{}
	readyOnce sync.Once
	exitChan  chan struct{}
	exitOnce  sync.Once
}

func newBootState(app *App) *bootState {
	return &bootState{
		app:       app,
		readyChan: make(chan struct{}),
		exitChan:  make(chan struct{}),
	}
}

var boot = newBootState(NewApp())

// Setenv convert property syntax to env.
func Setenv(key string, value string) {
	key = convertToEnv(key)
	err := os.Setenv(key, value)
	utils.Panic(err).When(err != nil)
}

// Run starts the global boot app, waits for OS interrupt / SIGTERM or Shutdown(),
// and performs graceful shutdown.
func Run(resourceLocator ...ResourceLocator) error {
	return RunContext(context.Background(), resourceLocator...)
}

// RunContext starts the global boot app with a parent context, waits for OS
// interrupt / SIGTERM, parent context cancellation, or Shutdown(), and performs
// graceful shutdown. After receiving the first signal, default OS signal behavior
// is restored immediately so a second Ctrl+C can force exit.
func RunContext(ctx context.Context, resourceLocator ...ResourceLocator) error {
	if ctx == nil {
		ctx = context.Background()
	}
	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	stopAfter := context.AfterFunc(sigCtx, stop)
	defer stopAfter()

	b := boot
	if err := b.app.Start(sigCtx, resourceLocator...); err != nil {
		return err
	}
	b.readyOnce.Do(func() {
		close(b.readyChan)
	})

	select {
	case <-sigCtx.Done():
		b.requestExit("context canceled: " + context.Cause(sigCtx).Error())
	case <-b.exitChan:
	}

	return b.app.Stop(context.Background())
}

func (b *bootState) requestExit(msg ...string) {
	b.exitOnce.Do(func() {
		if logger := b.app.container.getLogger(); logger != nil {
			logger.Info(fmt.Sprintf("program will exit %s", strings.Join(msg, ", ")))
		}
		close(b.exitChan)
	})
}

// Shutdown signals the global boot app to exit gracefully.
func Shutdown(msg ...string) {
	boot.requestExit(msg...)
}

// Ready returns a channel closed once the global boot app has started.
func Ready() <-chan struct{} {
	return boot.readyChan
}

// Properties returns the dynamic properties of the global boot app.
func Properties() *dync.Properties {
	return boot.app.Properties()
}

// Use applies one or more Modules onto the global boot app.
func Use(modules ...Module) {
	boot.app.Use(modules...)
}

// OnProperty binding a callback when the property key loaded.
func OnProperty(key string, fn any) {
	boot.app.OnProperty(key, fn)
}

// Property set property key/value.
func Property(key string, value any) {
	err := boot.app.Property(key, value)
	utils.Panic(err).When(err != nil)
}

// Accept register bean to Ioc container.
func Accept(b *BeanDefinition) *BeanDefinition {
	return boot.app.Accept(b)
}

// Object register bean to Ioc container.
func Object(i any) *BeanDefinition {
	return boot.app.Accept(NewBean(reflect.ValueOf(i)).Caller(2))
}

// Provide register bean to Ioc container.
func Provide(ctor any, args ...arg.Arg) *BeanDefinition {
	return boot.app.Accept(NewBean(ctor, args...).Caller(2))
}

// Configuration scan the object `i` has `NewXXX` methods to Ioc container.
func Configuration(i any) *BeanDefinition {
	bd, ok := i.(*BeanDefinition)
	if !ok {
		bd = NewBean(i).Caller(2)
	}
	return boot.app.Configuration(bd)
}

// Go start a goroutine managed by the IoC container.
func Go(fn func(ctx context.Context)) {
	boot.app.Go(fn)
}

// AllowCircularReferences enable circular-references.
func AllowCircularReferences() {
	boot.app.AllowCircularReferences()
}
