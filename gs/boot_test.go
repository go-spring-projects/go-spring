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
	"os"
	"sync/atomic"
	"testing"

	"go-spring.dev/spring/internal/utils/assert"
)

type bootCfgSample struct{}

func (c *bootCfgSample) NewBootVal() *struct{ Tag string } {
	return &struct{ Tag string }{Tag: "boot"}
}

func TestBootFacade(t *testing.T) {
	t.Run("boot facade lifecycle", func(t *testing.T) {
		orig := boot
		boot = newBootState(NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner()))
		defer func() { boot = orig }()

		t.Setenv("GS_BOOT_SETENV_TEST", "")
		Setenv("boot.setenv.test", "ok")
		assert.Equal(t, os.Getenv("GS_BOOT_SETENV_TEST"), "ok")

		Property("boot.key", "boot-val")
		var seen string
		OnProperty("boot.key", func(v string) { seen = v })
		AllowCircularReferences()

		Object(&stopDeadlineBean{
			onStart: func(ctx context.Context) {},
			onStop:  func(ctx context.Context) {},
		})
		Accept(NewBean(&struct{ A int }{A: 1}).Name("accepted"))
		Configuration(new(bootCfgSample)).Name("customBootCfg")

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

		<-Ready()
		Shutdown("boot test stop")
		assert.Nil(t, <-done)
		assert.Equal(t, seen, "boot-val")
		assert.True(t, providedOK)
		assert.True(t, goExited.Load())
	})

	t.Run("boot RunContext, Ready, Properties, Use, and start error", func(t *testing.T) {
		orig := boot
		boot = newBootState(NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner()))
		defer func() { boot = orig }()

		var modApplied bool
		Use(func(c Container) {
			modApplied = true
			_ = c.Property("mod.key", "mod-val")
		})

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			done <- RunContext(ctx, &memLocator{})
		}()

		<-Ready()
		assert.True(t, modApplied)
		assert.Equal(t, Properties().Get("mod.key"), "mod-val")

		cancel()
		assert.Nil(t, <-done)

		// nil ctx fallback on boot RunContext
		boot = newBootState(NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner()))
		done2 := make(chan error, 1)
		go func() {
			done2 <- RunContext(nil, &memLocator{})
		}()
		<-Ready()
		Shutdown("stop nil ctx")
		assert.Nil(t, <-done2)

		// Start error returned directly by RunContext
		boot = newBootState(NewApp(WithoutSystemEnv(), WithoutCmdArgs(), WithoutBanner()))
		OnProperty("missing.boot.prop", func(v int) {})
		assert.NotNil(t, RunContext(context.Background(), &memLocator{}))
	})
}
