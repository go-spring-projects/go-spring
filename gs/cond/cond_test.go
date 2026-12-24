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

package cond

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"go-spring.dev/spring/conf"
	"go-spring.dev/spring/internal/utils/assert"
)

type fakeBeanDef struct {
	id string
}

func (b *fakeBeanDef) Type() reflect.Type   { return nil }
func (b *fakeBeanDef) Value() reflect.Value { return reflect.Value{} }
func (b *fakeBeanDef) Interface() any       { return nil }
func (b *fakeBeanDef) ID() string           { return b.id }
func (b *fakeBeanDef) BeanName() string     { return b.id }
func (b *fakeBeanDef) TypeName() string     { return b.id }
func (b *fakeBeanDef) Created() bool        { return false }
func (b *fakeBeanDef) Wired() bool          { return false }

type fakeCondCtx struct {
	props  map[string]string
	beans  map[BeanSelector][]BeanDefinition
	findFn func(selector BeanSelector) ([]BeanDefinition, error)
}

func (c *fakeCondCtx) Has(key string) bool {
	_, ok := c.props[key]
	return ok
}

func (c *fakeCondCtx) Prop(key string, opts ...conf.GetOption) string {
	return c.props[key]
}

func (c *fakeCondCtx) Find(selector BeanSelector) ([]BeanDefinition, error) {
	if c.findFn != nil {
		return c.findFn(selector)
	}
	return c.beans[selector], nil
}

func TestOK(t *testing.T) {
	ok, err := OK().Matches(&fakeCondCtx{})
	assert.Nil(t, err)
	assert.True(t, ok)
}

func TestNot(t *testing.T) {
	ok, err := Not(OK()).Matches(&fakeCondCtx{})
	assert.Nil(t, err)
	assert.False(t, ok)
}

func TestOnProperty(t *testing.T) {
	t.Run("no property & no HavingValue & no MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a").Matches(&fakeCondCtx{})
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("has property & no HavingValue & no MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a").Matches(&fakeCondCtx{props: map[string]string{"a": ""}})
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("no property & has HavingValue & no MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a", HavingValue("a")).Matches(&fakeCondCtx{})
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("diff property & has HavingValue & no MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a", HavingValue("a")).Matches(&fakeCondCtx{props: map[string]string{"a": "b"}})
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("same property & has HavingValue & no MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a", HavingValue("a")).Matches(&fakeCondCtx{props: map[string]string{"a": "a"}})
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("no property & no HavingValue & has MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a", MatchIfMissing()).Matches(&fakeCondCtx{})
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("has property & no HavingValue & has MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a", MatchIfMissing()).Matches(&fakeCondCtx{props: map[string]string{"a": ""}})
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("no property & has HavingValue & has MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a", HavingValue("a"), MatchIfMissing()).Matches(&fakeCondCtx{})
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("diff property & has HavingValue & has MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a", HavingValue("a"), MatchIfMissing()).Matches(&fakeCondCtx{props: map[string]string{"a": "b"}})
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("same property & has HavingValue & has MatchIfMissing", func(t *testing.T) {
		ok, err := OnProperty("a", HavingValue("a"), MatchIfMissing()).Matches(&fakeCondCtx{props: map[string]string{"a": "a"}})
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("go expression", func(t *testing.T) {
		testcases := []struct {
			propValue    string
			expression   string
			expectResult bool
		}{
			{"a", "go:$==\"a\"", true},
			{"a", "go:$==\"b\"", false},
			{"3", "go:$==3", true},
			{"3", "go:$==4", false},
			{"3", "go:$>1&&$<5", true},
			{"false", "go:$", false},
			{"false", "go:!$", true},
		}
		for _, tc := range testcases {
			ctx := &fakeCondCtx{props: map[string]string{"a": tc.propValue}}
			ok, err := OnProperty("a", HavingValue(tc.expression)).Matches(ctx)
			assert.Nil(t, err)
			assert.Equal(t, ok, tc.expectResult)
		}
	})
}

func TestOnMissingProperty(t *testing.T) {
	t.Run("no property", func(t *testing.T) {
		ok, err := OnMissingProperty("a").Matches(&fakeCondCtx{})
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("has property", func(t *testing.T) {
		ok, err := OnMissingProperty("a").Matches(&fakeCondCtx{props: map[string]string{"a": "1"}})
		assert.Nil(t, err)
		assert.False(t, ok)
	})
}

func TestOnBean(t *testing.T) {
	t.Run("return error", func(t *testing.T) {
		ctx := &fakeCondCtx{findFn: func(BeanSelector) ([]BeanDefinition, error) { return nil, errors.New("error") }}
		ok, err := OnBean("a").Matches(ctx)
		assert.Error(t, err, "error")
		assert.False(t, ok)
	})
	t.Run("no bean", func(t *testing.T) {
		ok, err := OnBean("a").Matches(&fakeCondCtx{})
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("one bean", func(t *testing.T) {
		ctx := &fakeCondCtx{beans: map[BeanSelector][]BeanDefinition{"a": {&fakeBeanDef{id: "a"}}}}
		ok, err := OnBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("more than one beans", func(t *testing.T) {
		ctx := &fakeCondCtx{beans: map[BeanSelector][]BeanDefinition{"a": {&fakeBeanDef{id: "a1"}, &fakeBeanDef{id: "a2"}}}}
		ok, err := OnBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
}

func TestOnMissingBean(t *testing.T) {
	t.Run("return error", func(t *testing.T) {
		ctx := &fakeCondCtx{findFn: func(BeanSelector) ([]BeanDefinition, error) { return nil, errors.New("error") }}
		ok, err := OnMissingBean("a").Matches(ctx)
		assert.Error(t, err, "error")
		assert.False(t, ok)
	})
	t.Run("no bean", func(t *testing.T) {
		ok, err := OnMissingBean("a").Matches(&fakeCondCtx{})
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("one bean", func(t *testing.T) {
		ctx := &fakeCondCtx{beans: map[BeanSelector][]BeanDefinition{"a": {&fakeBeanDef{id: "a"}}}}
		ok, err := OnMissingBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("more than one beans", func(t *testing.T) {
		ctx := &fakeCondCtx{beans: map[BeanSelector][]BeanDefinition{"a": {&fakeBeanDef{id: "a1"}, &fakeBeanDef{id: "a2"}}}}
		ok, err := OnMissingBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
}

func TestOnSingleBean(t *testing.T) {
	t.Run("return error", func(t *testing.T) {
		ctx := &fakeCondCtx{findFn: func(BeanSelector) ([]BeanDefinition, error) { return nil, errors.New("error") }}
		ok, err := OnSingleBean("a").Matches(ctx)
		assert.Error(t, err, "error")
		assert.False(t, ok)
	})
	t.Run("no bean", func(t *testing.T) {
		ok, err := OnSingleBean("a").Matches(&fakeCondCtx{})
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("one bean", func(t *testing.T) {
		ctx := &fakeCondCtx{beans: map[BeanSelector][]BeanDefinition{"a": {&fakeBeanDef{id: "a"}}}}
		ok, err := OnSingleBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("more than one beans", func(t *testing.T) {
		ctx := &fakeCondCtx{beans: map[BeanSelector][]BeanDefinition{"a": {&fakeBeanDef{id: "a1"}, &fakeBeanDef{id: "a2"}}}}
		ok, err := OnSingleBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
}

func TestOnExpression(t *testing.T) {
	t.Run("empty expression", func(t *testing.T) {
		ok, err := OnExpression("   ").Matches(&fakeCondCtx{})
		assert.Error(t, err, "empty expression")
		assert.False(t, ok)
	})

	t.Run("prop, val and has helpers", func(t *testing.T) {
		ctx := &fakeCondCtx{
			props: map[string]string{
				"env":      "prod",
				"port":     "8080",
				"replicas": "1",
				"retry":    "0",
				"code":     "t",
				"flag":     "true",
			},
		}

		ok, err := OnExpression(`has("env") && prop("env") == "prod" && val("port") >= 8080 && prop("missing", "def") == "def"`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = OnExpression(`val("port") < 1000`).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)

		// "0", "1", "t", "f" must NOT be misparsed as bool
		ok, err = OnExpression(`val("replicas") >= 1 && val("retry") == 0 && val("code") == "t" && val("flag") == true`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})

	t.Run("hasBean helper and find error", func(t *testing.T) {
		ctx := &fakeCondCtx{
			findFn: func(sel BeanSelector) ([]BeanDefinition, error) {
				if sel == "svc" {
					return []BeanDefinition{&fakeBeanDef{id: "svc"}}, nil
				}
				return nil, errors.New("find err")
			},
		}
		ok, err := OnExpression(`hasBean("svc")`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = OnExpression(`hasBean("broken")`).Matches(ctx)
		assert.Error(t, err, "find err")
		assert.False(t, ok)
	})

	t.Run("non-bool expression", func(t *testing.T) {
		ok, err := OnExpression(`1 + 2`).Matches(&fakeCondCtx{})
		assert.Error(t, err, "doesn't return bool")
		assert.False(t, ok)
	})
}

func TestOnMatches(t *testing.T) {
	ok, err := OnMatches(func(ctx Context) (bool, error) {
		return false, nil
	}).Matches(&fakeCondCtx{})
	assert.Nil(t, err)
	assert.False(t, ok)
}

func TestOnProfile(t *testing.T) {
	t.Run("no property", func(t *testing.T) {
		ok, err := OnProfile("test").Matches(&fakeCondCtx{})
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("diff property", func(t *testing.T) {
		ctx := &fakeCondCtx{props: map[string]string{"spring.config.profiles": "dev"}}
		ok, err := OnProfile("test").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("same property", func(t *testing.T) {
		ctx := &fakeCondCtx{props: map[string]string{"spring.config.profiles": "test"}}
		ok, err := OnProfile("test").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("multi profiles and array profiles and empty token", func(t *testing.T) {
		ctx := &fakeCondCtx{props: map[string]string{"spring.config.profiles": "dev, test , prod,"}}
		ok, err := OnProfile("test").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = OnProfile("staging").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)

		// empty profile target never matches
		ok, err = OnProfile("").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)

		// YAML/TOML array form spring.config.profiles[0], [1]
		ctx2 := &fakeCondCtx{
			props: map[string]string{
				"spring.config.profiles":    "",
				"spring.config.profiles[0]": "dev",
				"spring.config.profiles[1]": "local",
			},
		}
		ok, err = OnProfile("local").Matches(ctx2)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
}

func TestConditional(t *testing.T) {
	ctx := &fakeCondCtx{}
	t.Run("ok && ", func(t *testing.T) {
		ok, err := On(OK()).And().Matches(ctx)
		assert.Error(t, err, "no condition in last node")
		assert.False(t, ok)
	})
	t.Run("ok && !ok", func(t *testing.T) {
		ok, err := On(OK()).And().On(Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("ok || ", func(t *testing.T) {
		ok, err := On(OK()).Or().Matches(ctx)
		assert.Error(t, err, "no condition in last node")
		assert.False(t, ok)
	})
	t.Run("ok || !ok", func(t *testing.T) {
		ok, err := On(OK()).Or().On(Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
}

func TestGroup(t *testing.T) {
	ctx := &fakeCondCtx{}
	t.Run("ok && ", func(t *testing.T) {
		ok, err := Group(And, OK()).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("ok && !ok", func(t *testing.T) {
		ok, err := Group(And, OK(), Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("ok || ", func(t *testing.T) {
		ok, err := Group(Or, OK()).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("ok || !ok", func(t *testing.T) {
		ok, err := Group(Or, OK(), Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("none and edge cases", func(t *testing.T) {
		ok, err := Group(None, Not(OK()), Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = Group(None, Not(OK()), OK()).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)

		ok, err = Group(And).Matches(ctx)
		assert.Error(t, err, "no condition in group")
		assert.False(t, ok)

		ok, err = Group(Operator(99), OK()).Matches(ctx)
		assert.Error(t, err, "error condition operator 99")
		assert.False(t, ok)

		// OnProperty non-bool go expression error, compile error, runtime error, uint64 & float64 parsing
		ok, err = OnProperty("a", HavingValue("go:$+1")).Matches(&fakeCondCtx{props: map[string]string{"a": "3"}})
		assert.Error(t, err, "doesn't return bool")
		assert.False(t, ok)

		ok, err = OnProperty("a", HavingValue("go:invalid === expr")).Matches(&fakeCondCtx{props: map[string]string{"a": "3"}})
		assert.NotNil(t, err)
		assert.False(t, ok)

		ok, err = OnProperty("a", HavingValue("go:$<3")).Matches(&fakeCondCtx{props: map[string]string{"a": "abc"}})
		assert.NotNil(t, err)
		assert.False(t, ok)

		ok, err = OnProperty("a", HavingValue("go:$ != 0")).Matches(&fakeCondCtx{props: map[string]string{"a": "18446744073709551615"}})
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = OnProperty("a", HavingValue("go:$ > 3.0")).Matches(&fakeCondCtx{props: map[string]string{"a": "3.14"}})
		assert.Nil(t, err)
		assert.True(t, ok)

		// OnExpression missing prop without def, val with def, compile error, runtime error, cache hit
		ok, err = OnExpression(`prop("absent") == "" && val("absent", "42") == 42`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
		ok, err = OnExpression(`prop("absent") == "" && val("absent", "42") == 42`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = OnExpression(`invalid ===`).Matches(ctx)
		assert.NotNil(t, err)
		assert.False(t, ok)

		ok, err = OnExpression(`val("text") < 5`).Matches(&fakeCondCtx{props: map[string]string{"text": "hello"}})
		assert.NotNil(t, err)
		assert.False(t, ok)

		// OnProfile array form miss (reaches end of array)
		ctxArr := &fakeCondCtx{
			props: map[string]string{
				"spring.config.profiles":    "",
				"spring.config.profiles[0]": "dev",
			},
		}
		ok, err = OnProfile("prod").Matches(ctxArr)
		assert.Nil(t, err)
		assert.False(t, ok)

		// Group error propagation & Or all-false
		errCond := FuncCond(func(Context) (bool, error) {
			return false, errors.New("cond boom")
		})

		ok, err = Group(Or, errCond).Matches(ctx)
		assert.Error(t, err, "cond boom")
		assert.False(t, ok)

		ok, err = Group(Or, Not(OK()), Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)

		ok, err = Group(And, errCond).Matches(ctx)
		assert.Error(t, err, "cond boom")
		assert.False(t, ok)

		ok, err = Group(None, errCond).Matches(ctx)
		assert.Error(t, err, "cond boom")
		assert.False(t, ok)

		// conditional empty head, error propagation, Or fallthrough, And short-circuit, implicit And, bad op
		ok, err = New().Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = On(errCond).And().On(OK()).Matches(ctx)
		assert.Error(t, err, "cond boom")
		assert.False(t, ok)

		ok, err = On(Not(OK())).Or().On(OK()).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = On(Not(OK())).And().On(OK()).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)

		ok, err = On(OK()).On(Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)

		badNode := &node{cond: OK(), op: Operator(99), next: &node{cond: OK()}}
		ok, err = badNode.Matches(ctx)
		assert.Error(t, err, "error condition operator 99")
		assert.False(t, ok)
	})
}

type customCond struct{}

func (customCond) Matches(Context) (bool, error) { return true, nil }

func TestConditionString(t *testing.T) {
	bd := &fakeBeanDef{id: "pkg.Svc:main"}

	assert.Equal(t, fmt.Sprint(OnProperty("http.addr")), `OnProperty("http.addr")`)
	assert.Equal(t, fmt.Sprint(OnProperty("env", HavingValue("prod"), MatchIfMissing())), `OnProperty("env", having="prod", matchIfMissing=true)`)
	assert.Equal(t, fmt.Sprint(OnMissingProperty("legacy")), `OnMissingProperty("legacy")`)
	assert.Equal(t, fmt.Sprint(OnBean("svc")), `OnBean("svc")`)
	assert.Equal(t, fmt.Sprint(OnBean(bd)), `OnBean(pkg.Svc:main)`)
	assert.Equal(t, fmt.Sprint(OnBean(reflect.TypeOf((*error)(nil)).Elem())), `OnBean(error)`)
	assert.Equal(t, fmt.Sprint(OnBean((*error)(nil))), `OnBean(error)`)
	assert.Equal(t, fmt.Sprint(OnBean(nil)), `OnBean(<nil>)`)
	assert.Equal(t, fmt.Sprint(OnMissingBean("cache")), `OnMissingBean("cache")`)
	assert.Equal(t, fmt.Sprint(OnSingleBean("db")), `OnSingleBean("db")`)
	assert.Equal(t, fmt.Sprint(OnExpression(`val("p") > 0`)), `OnExpression("val(\"p\") > 0")`)
	assert.Equal(t, fmt.Sprint(OnProfile("prod")), `OnProfile("prod")`)
	assert.Equal(t, fmt.Sprint(OnMatches(func(Context) (bool, error) { return true, nil })), `OnMatches(func)`)
	assert.Equal(t, fmt.Sprint(Not(OnProfile("dev"))), `Not(OnProfile("dev"))`)
	assert.Equal(t, fmt.Sprint(Not(nil)), `Not(<nil>)`)
	assert.Equal(t, fmt.Sprint(On(customCond{})), `cond.customCond`)
	assert.Equal(t, fmt.Sprint(Group(And, OnProfile("prod"), OnProperty("a"))), `AND(OnProfile("prod"), OnProperty("a"))`)
	assert.Equal(t, fmt.Sprint(Group(Or, OnProfile("a"), OnProfile("b"))), `OR(OnProfile("a"), OnProfile("b"))`)
	assert.Equal(t, fmt.Sprint(Group(None, OnProfile("a"))), `NONE(OnProfile("a"))`)
	assert.Equal(t, fmt.Sprint(Group(Operator(99), OnProfile("a"))), `OP(99)(OnProfile("a"))`)
	assert.Equal(t, fmt.Sprint(OnProfile("prod").And().OnProperty("a").Or().OnProperty("b")), `(OnProfile("prod") AND (OnProperty("a") OR OnProperty("b")))`)
	assert.Equal(t, fmt.Sprint(New()), ``)
}

type propsCondCtx struct {
	p *conf.Properties
}

func (c *propsCondCtx) Has(key string) bool                            { return c.p.Has(key) }
func (c *propsCondCtx) Prop(key string, opts ...conf.GetOption) string { return c.p.Get(key, opts...) }
func (c *propsCondCtx) Find(BeanSelector) ([]BeanDefinition, error)    { return nil, nil }

func TestOnExpressionNullVsEmptyWithRealProperties(t *testing.T) {
	p, err := conf.Bytes([]byte("prometheus:\nport: null\nlimit: \"\"\n"), ".yaml")
	assert.Nil(t, err)
	ctx := &propsCondCtx{p: p}

	ok, err := OnProperty("prometheus").Matches(ctx)
	assert.Nil(t, err)
	assert.True(t, ok)

	ok, err = OnExpression(`has("prometheus") && prop("port", "8080") == "8080" && val("port", "8080") == 8080 && prop("limit", "512MiB") == "" && val("limit", "512MiB") == ""`).Matches(ctx)
	assert.Nil(t, err)
	assert.True(t, ok)
}
