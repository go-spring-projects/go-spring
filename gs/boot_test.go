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
	"sync/atomic"
	"testing"

	"go-spring.dev/spring/internal/utils/assert"
)

type bootCfgSample struct{}

func (c *bootCfgSample) NewBootVal() *struct{ Tag string } {
	return &struct{ Tag string }{Tag: "boot"}
}

func TestBootFacadeAndShutdownHelpers(t *testing.T) {
	t.Setenv("GS_SPRING_CONFIG_PROFILES", "")
	t.Setenv("GS_SPRING_CONFIG_BANNER", "false")

	t.Run("boot facade lifecycle", func(t *testing.T) {
		orig := bootApp
		bootApp = NewApp()
		defer func() { bootApp = orig }()

		Property("boot.key", "boot-val")
		var seen string
		OnProperty("boot.key", func(v string) { seen = v })
		AllowCircularReferences()

		started := make(chan struct{})
		Object(&stopDeadlineBean{
			onStart: func(ctx context.Context) { close(started) },
			onStop:  func(ctx context.Context) {},
		})
		Accept(NewBean(&struct{ A int }{A: 1}).Name("accepted"))
		Configuration(new(bootCfgSample))

		var providedOK bool
		Provide(func(v *struct{ Tag string }) *struct{ Done bool } {
			providedOK = v.Tag == "boot"
			return &struct{ Done bool }{Done: true}
		})

		var goExited atomic.Bool
		Go(func(ctx context.Context) {
			<-ctx.Done()
			goExited.Store(true)
		})

		done := make(chan error, 1)
		go func() {
			done <- Run(&memLocator{})
		}()

		<-started
		Shutdown("boot test stop")
		assert.Nil(t, <-done)
		assert.Equal(t, seen, "boot-val")
		assert.True(t, providedOK)
		assert.True(t, goExited.Load())
	})

	t.Run("ShutdownContext with attached app and fallback", func(t *testing.T) {
		orig := bootApp
		bootApp = NewApp()
		defer func() { bootApp = orig }()

		// Attached app via context
		app := NewApp()
		app.Object(&stopDeadlineBean{
			onStart: func(ctx context.Context) {
				go ShutdownContext(ctx, "from ctx")
			},
			onStop: func(ctx context.Context) {},
		})
		assert.Nil(t, app.Run(&memLocator{}))

		// Fallback to bootApp when context has no shutdown hook
		bootStarted := make(chan struct{})
		Object(&stopDeadlineBean{
			onStart: func(ctx context.Context) { close(bootStarted) },
			onStop:  func(ctx context.Context) {},
		})
		done := make(chan error, 1)
		go func() {
			done <- Run(&memLocator{})
		}()
		<-bootStarted
		ShutdownContext(context.Background(), "fallback")
		assert.Nil(t, <-done)
	})

	t.Run("ShutdownError with attached app and fallback", func(t *testing.T) {
		orig := bootApp
		bootApp = NewApp()
		defer func() { bootApp = orig }()

		wantErr := errors.New("fatal startup err")

		// Attached app via context returns error from Run
		app := NewApp()
		app.Object(&stopDeadlineBean{
			onStart: func(ctx context.Context) {
				go ShutdownError(ctx, wantErr, "fatal")
			},
			onStop: func(ctx context.Context) {},
		})
		err := app.Run(&memLocator{})
		assert.Equal(t, err, wantErr)

		// Fallback to bootApp returns error from Run
		bootStarted := make(chan struct{})
		Object(&stopDeadlineBean{
			onStart: func(ctx context.Context) { close(bootStarted) },
			onStop:  func(ctx context.Context) {},
		})
		done := make(chan error, 1)
		go func() {
			done <- Run(&memLocator{})
		}()
		<-bootStarted
		ShutdownError(context.Background(), wantErr, "fallback fatal")
		assert.Equal(t, <-done, wantErr)
	})
}
