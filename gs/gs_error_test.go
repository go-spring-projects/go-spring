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
	"strings"
	"testing"

	"go-spring.dev/spring/gs/arg"
	"go-spring.dev/spring/internal/utils/assert"
)

type errTableMgr struct {
	err error
}

func (m *errTableMgr) OnInit(ctx context.Context) error {
	return m.err
}

type errServerCfg struct {
	TableMgr *errTableMgr `autowire:""`
}

type errNodeBuilder struct{}
type errRegOpt func()
type errRegistry struct{}
type errEngineOpt func()
type errEngine struct{}
type errAdminService struct{}

func TestWiringError_DeepChainRootCauseFirst(t *testing.T) {
	rootCause := errors.New("errno: 14, endpoint 127.0.0.1:9530: UNAVAILABLE")

	c := New()
	c.Provide(func() *errTableMgr {
		return &errTableMgr{err: rootCause}
	}).Name("NewTableServiceManager")

	c.Object(new(errServerCfg))

	c.Provide(func(cfg *errServerCfg) *errNodeBuilder {
		return &errNodeBuilder{}
	}).Name("NewEWMABuilder")

	withBuilder := func(b *errNodeBuilder) errRegOpt { return func() {} }
	c.Provide(func(opts ...errRegOpt) *errRegistry {
		return &errRegistry{}
	}, arg.Option(withBuilder)).Name("NewRegistry")

	withReg := func(r *errRegistry) errEngineOpt { return func() {} }
	c.Provide(func(opts ...errEngineOpt) *errEngine {
		return &errEngine{}
	}, arg.Option(withReg)).Name("NewEngine")

	c.Provide(func(e *errEngine) *errAdminService {
		return &errAdminService{}
	}).Name("AdminService")

	err := c.Refresh()
	assert.NotNil(t, err)

	// Preserves errors.Is / errors.As for root cause and structured WiringError.
	assert.True(t, errors.Is(err, rootCause))
	var we *WiringError
	assert.True(t, errors.As(err, &we))
	assert.Equal(t, we.Op, "container refresh failed")
	assert.Equal(t, len(we.Frames), 6)
	assert.Equal(t, we.Frames[5].Stage, "init")

	msg := err.Error()
	t.Log("\n" + msg)

	// Native Go stack style: "<op>: <cause>" followed by continuous root-cause-first frames.
	assert.False(t, strings.Contains(msg, "resolve method bean"))
	assert.False(t, strings.Contains(msg, "resolver method bean"))
	assert.True(t, strings.HasPrefix(msg, "container refresh failed: errno: 14, endpoint 127.0.0.1:9530: UNAVAILABLE\n"))

	idx1 := strings.Index(msg, "\ngo-spring.dev/spring/gs.errTableMgr (name=NewTableServiceManager)\n\t")
	idx2 := strings.Index(msg, "\ngo-spring.dev/spring/gs.errServerCfg.TableMgr\n\t")
	idx3 := strings.Index(msg, "\ngo-spring.dev/spring/gs.errNodeBuilder (name=NewEWMABuilder)\n\t")
	idx4 := strings.Index(msg, "\ngo-spring.dev/spring/gs.errRegistry (name=NewRegistry)\n\t")
	idx5 := strings.Index(msg, "\ngo-spring.dev/spring/gs.errEngine (name=NewEngine)\n\t")
	idx6 := strings.Index(msg, "\ngo-spring.dev/spring/gs.errAdminService (name=AdminService)\n\t")
	assert.True(t, idx1 > 0 && idx2 > idx1 && idx3 > idx2 && idx4 > idx3 && idx5 > idx4 && idx6 > idx5)
}

func TestWiringError_SingleBeanStagesAndCircularAndLazy(t *testing.T) {
	t.Run("single bean bind error shows cause and bean field frame", func(t *testing.T) {
		type dbCfg struct {
			Host string `value:"${db.host}"`
		}
		c := New()
		c.Object(new(dbCfg))
		err := c.Refresh()
		assert.NotNil(t, err)
		msg := err.Error()
		assert.True(t, strings.HasPrefix(msg, "container refresh failed: bind dbCfg.Host error:"))
		assert.True(t, strings.Contains(msg, "\ngo-spring.dev/spring/gs.dbCfg.Host\n\t"))
	})

	t.Run("circular reference shows found circle autowire and cycle frames", func(t *testing.T) {
		type cycA struct{}
		type cycB struct{}
		c := New()
		c.Provide(func(b *cycB) *cycA { return &cycA{} }).Name("A")
		c.Provide(func(a *cycA) *cycB { return &cycB{} }).Name("B")
		err := c.Refresh()
		assert.NotNil(t, err)
		msg := err.Error()
		assert.True(t, strings.HasPrefix(msg, "container refresh failed: found circle autowire\n"))
		assert.True(t, strings.Contains(msg, "go-spring.dev/spring/gs.cycA (name=A)\n\t"))
		assert.True(t, strings.Contains(msg, "go-spring.dev/spring/gs.cycB (name=B)\n\t"))
	})

	t.Run("lazy field failure reports owning bean and field frame", func(t *testing.T) {
		type lazyOwner struct {
			Missing *struct{ M int } `autowire:",lazy"`
		}
		c := New()
		c.AllowCircularReferences()
		c.Object(new(lazyOwner))
		err := c.Refresh()
		assert.NotNil(t, err)
		msg := err.Error()
		assert.True(t, strings.HasPrefix(msg, "container refresh failed: can't find bean"))
		assert.True(t, strings.Contains(msg, "\ngo-spring.dev/spring/gs.lazyOwner.Missing\n\t"))
	})

	t.Run("WiringError edge helpers", func(t *testing.T) {
		emptyNoCause := &WiringError{Op: "op"}
		assert.Equal(t, emptyNoCause.Error(), "op")

		namedWithField := WiringFrame{
			Bean:  NewBean(new(errServerCfg)).Name("customCfg"),
			Field: "TableMgr",
		}
		assert.Equal(t, namedWithField.beanWithField(), "go-spring.dev/spring/gs.errServerCfg.TableMgr (name=customCfg)")

		depFrame := WiringFrame{
			Bean:  NewBean(new(errServerCfg)),
			Stage: "depends-on",
			Step:  "depends-on foo",
		}
		assert.Equal(t, depFrame.frameLabel(), "go-spring.dev/spring/gs.errServerCfg (depends-on foo)")

		nilBeanFrame := WiringFrame{Field: "F"}
		assert.Equal(t, nilBeanFrame.beanWithField(), "F")
		assert.Equal(t, trimRootTypePrefix("plain"), "plain")

		bd := NewBean(&struct{ K int }{}).Name("")
		assert.Equal(t, bd.displayName(), "struct { K int }")

		// Package path whose directory differs from package name keeps full qualifier.
		diffPkg := &BeanDefinition{typeName: "example.com/foo/pkg.Bar", name: "Bar"}
		assert.Equal(t, diffPkg.displayName(), "example.com/foo/pkg.Bar")
	})
}
