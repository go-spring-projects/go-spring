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
	"testing"

	"go-spring.dev/spring/gs/arg"
	"go-spring.dev/spring/gs/cond"
	"go-spring.dev/spring/internal/utils/assert"
)

func TestContextMethodsAndErrors(t *testing.T) {
	assert.Nil(t, FromContext(context.Background()))

	type ctxHolder struct {
		Ctx Context `autowire:""`
	}
	type sampleBean struct {
		Name string `value:"${app.name}"`
	}
	type brokenBean struct {
		Missing *struct{ X int } `autowire:""`
	}

	c := New()
	assert.Nil(t, c.Property("app.name", "demo"))
	assert.Nil(t, c.Property("app.greeting", "hi ${app.name}"))
	holder := new(ctxHolder)
	c.Object(holder)
	c.Object(new(sampleBean))
	assert.Nil(t, c.Refresh())

	ctx := holder.Ctx

	// Property helpers on Context
	assert.Equal(t, ctx.Keys(), []string{"app.greeting", "app.name"})
	assert.True(t, ctx.Has("app.name"))
	assert.Equal(t, ctx.Prop("app.name"), "demo")

	resolved, err := ctx.Resolve("msg=${app.greeting}")
	assert.Nil(t, err)
	assert.Equal(t, resolved, "msg=hi demo")

	var bound struct {
		Name string `value:"${app.name}"`
	}
	assert.Nil(t, ctx.Bind(&bound))
	assert.Equal(t, bound.Name, "demo")

	// Get error paths
	assert.Error(t, ctx.Get(nil), "i can't be nil")
	assert.Error(t, ctx.Get(123), "i must be pointer")
	var missing *struct{ Z int }
	assert.Error(t, ctx.Get(&missing), "get bean failed")

	// Wire error paths
	_, err = ctx.Wire(nil)
	assert.Error(t, err, "objOrCtor can't be nil")
	_, err = ctx.Wire(new(brokenBean))
	assert.Error(t, err, "wire bean failed")

	// Invoke error paths
	_, err = ctx.Invoke(nil)
	assert.Error(t, err, "fn should be func type")
	_, err = ctx.Invoke("not-a-func")
	assert.Error(t, err, "fn should be func type")
	_, err = ctx.Invoke(func() {}, arg.Value(1))
	assert.Error(t, err, "function has no args")
	_, err = ctx.Invoke(func(x *struct{ Z int }) {})
	assert.Error(t, err, "invoke failed")
	assert.Error(t, err, "can't find bean")
	_, err = ctx.Invoke(func() error { return errors.New("invoke boom") })
	assert.Error(t, err, "invoke failed")
	assert.Error(t, err, "invoke boom")

	// Auto-cleared container Get/Wire errors
	c2 := New()
	c2.Object(new(sampleBean))
	assert.Nil(t, c2.Property("app.name", "x"))
	assert.Nil(t, c2.Refresh())
	var sb *sampleBean
	assert.Error(t, c2.(Context).Get(&sb), "Ioc container is auto cleared")
	_, err = c2.(Context).Wire(new(sampleBean))
	assert.Error(t, err, "Ioc container is auto cleared")

	// Find error propagation when a bean's condition errors
	c3 := New()
	c3.Object(&struct{ K int }{}).Name("badCond").On(cond.OnMatches(func(ctx cond.Context) (bool, error) {
		return false, errors.New("cond failed")
	}))
	_, err = c3.(*container).Find("badCond")
	assert.Error(t, err, "cond failed")
}
