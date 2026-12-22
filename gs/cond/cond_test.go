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

	"go-spring.dev/spring/internal/utils"
	"go-spring.dev/spring/internal/utils/assert"
	"go.uber.org/mock/gomock"
)

func TestOK(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	ctx := NewMockContext(ctrl)
	ok, err := OK().Matches(ctx)
	assert.Nil(t, err)
	assert.True(t, ok)
}

func TestNot(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	ctx := NewMockContext(ctrl)
	ok, err := Not(OK()).Matches(ctx)
	assert.Nil(t, err)
	assert.False(t, ok)
}

func TestOnProperty(t *testing.T) {
	t.Run("no property & no HavingValue & no MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(false)
		ok, err := OnProperty("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("has property & no HavingValue & no MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(true)
		ok, err := OnProperty("a").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("no property & has HavingValue & no MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(false)
		ok, err := OnProperty("a", HavingValue("a")).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("diff property & has HavingValue & no MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(true)
		ctx.EXPECT().Prop("a").Return("b")
		ok, err := OnProperty("a", HavingValue("a")).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("same property & has HavingValue & no MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(true)
		ctx.EXPECT().Prop("a").Return("a")
		ok, err := OnProperty("a", HavingValue("a")).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("no property & no HavingValue & has MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(false)
		ok, err := OnProperty("a", MatchIfMissing()).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("has property & no HavingValue & has MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(true)
		ok, err := OnProperty("a", MatchIfMissing()).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("no property & has HavingValue & has MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(false)
		ok, err := OnProperty("a", HavingValue("a"), MatchIfMissing()).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("diff property & has HavingValue & has MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(true)
		ctx.EXPECT().Prop("a").Return("b")
		ok, err := OnProperty("a", HavingValue("a"), MatchIfMissing()).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("same property & has HavingValue & has MatchIfMissing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(true)
		ctx.EXPECT().Prop("a").Return("a")
		ok, err := OnProperty("a", HavingValue("a"), MatchIfMissing()).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("go expression", func(t *testing.T) {
		testcases := []struct {
			propValue    string
			expression   string
			expectResult bool
		}{
			{
				"a",
				"go:$==\"a\"",
				true,
			},
			{
				"a",
				"go:$==\"b\"",
				false,
			},
			{
				"3",
				"go:$==3",
				true,
			},
			{
				"3",
				"go:$==4",
				false,
			},
			{
				"3",
				"go:$>1&&$<5",
				true,
			},
			{
				"false",
				"go:$",
				false,
			},
			{
				"false",
				"go:!$",
				true,
			},
		}
		for _, testcase := range testcases {
			ctrl := gomock.NewController(t)
			ctx := NewMockContext(ctrl)
			ctx.EXPECT().Has("a").Return(true)
			ctx.EXPECT().Prop("a").Return(testcase.propValue)
			ok, err := OnProperty("a", HavingValue(testcase.expression)).Matches(ctx)
			assert.Nil(t, err)
			assert.Equal(t, ok, testcase.expectResult)
			ctrl.Finish()
		}
	})
}

func TestOnMissingProperty(t *testing.T) {
	t.Run("no property", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(false)
		ok, err := OnMissingProperty("a").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("has property", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("a").Return(true)
		ok, err := OnMissingProperty("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
}

func TestOnBean(t *testing.T) {
	t.Run("return error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return(nil, errors.New("error"))
		ok, err := OnBean("a").Matches(ctx)
		assert.Error(t, err, "error")
		assert.False(t, ok)
	})
	t.Run("no bean", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return(nil, nil)
		ok, err := OnBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("one bean", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return([]BeanDefinition{
			utils.NewMockBeanDefinition(nil),
		}, nil)
		ok, err := OnBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("more than one beans", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return([]BeanDefinition{
			utils.NewMockBeanDefinition(nil),
			utils.NewMockBeanDefinition(nil),
		}, nil)
		ok, err := OnBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
}

func TestOnMissingBean(t *testing.T) {
	t.Run("return error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return(nil, errors.New("error"))
		ok, err := OnMissingBean("a").Matches(ctx)
		assert.Error(t, err, "error")
		assert.False(t, ok)
	})
	t.Run("no bean", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return(nil, nil)
		ok, err := OnMissingBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("one bean", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return([]BeanDefinition{
			utils.NewMockBeanDefinition(nil),
		}, nil)
		ok, err := OnMissingBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("more than one beans", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return([]BeanDefinition{
			utils.NewMockBeanDefinition(nil),
			utils.NewMockBeanDefinition(nil),
		}, nil)
		ok, err := OnMissingBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
}

func TestOnSingleBean(t *testing.T) {
	t.Run("return error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return(nil, errors.New("error"))
		ok, err := OnSingleBean("a").Matches(ctx)
		assert.Error(t, err, "error")
		assert.False(t, ok)
	})
	t.Run("no bean", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return(nil, nil)
		ok, err := OnSingleBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("one bean", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return([]BeanDefinition{
			utils.NewMockBeanDefinition(nil),
		}, nil)
		ok, err := OnSingleBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("more than one beans", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("a").Return([]BeanDefinition{
			utils.NewMockBeanDefinition(nil),
			utils.NewMockBeanDefinition(nil),
		}, nil)
		ok, err := OnSingleBean("a").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
}

func TestOnExpression(t *testing.T) {
	t.Run("empty expression", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := OnExpression("   ").Matches(ctx)
		assert.Error(t, err, "empty expression")
		assert.False(t, ok)
	})

	t.Run("prop, val and has helpers", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("env").Return(true).AnyTimes()
		ctx.EXPECT().Prop("env").Return("prod").AnyTimes()
		ctx.EXPECT().Has("port").Return(true).AnyTimes()
		ctx.EXPECT().Prop("port").Return("8080").AnyTimes()
		ctx.EXPECT().Has("missing").Return(false).AnyTimes()

		ok, err := OnExpression(`has("env") && prop("env") == "prod" && val("port") >= 8080 && prop("missing", "def") == "def"`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = OnExpression(`val("port") < 1000`).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)

		// "0", "1", "t", "f" must NOT be misparsed as bool
		ctx.EXPECT().Has("replicas").Return(true).AnyTimes()
		ctx.EXPECT().Prop("replicas").Return("1").AnyTimes()
		ctx.EXPECT().Has("retry").Return(true).AnyTimes()
		ctx.EXPECT().Prop("retry").Return("0").AnyTimes()
		ctx.EXPECT().Has("code").Return(true).AnyTimes()
		ctx.EXPECT().Prop("code").Return("t").AnyTimes()
		ctx.EXPECT().Has("flag").Return(true).AnyTimes()
		ctx.EXPECT().Prop("flag").Return("true").AnyTimes()

		ok, err = OnExpression(`val("replicas") >= 1 && val("retry") == 0 && val("code") == "t" && val("flag") == true`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})

	t.Run("hasBean helper and find error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Find("svc").Return([]BeanDefinition{utils.NewMockBeanDefinition(nil)}, nil)
		ok, err := OnExpression(`hasBean("svc")`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ctx.EXPECT().Find("broken").Return(nil, errors.New("find err"))
		ok, err = OnExpression(`hasBean("broken")`).Matches(ctx)
		assert.Error(t, err, "find err")
		assert.False(t, ok)
	})

	t.Run("non-bool expression", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := OnExpression(`1 + 2`).Matches(ctx)
		assert.Error(t, err, "doesn't return bool")
		assert.False(t, ok)
	})
}

func TestOnMatches(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	ctx := NewMockContext(ctrl)
	ok, err := OnMatches(func(ctx Context) (bool, error) {
		return false, nil
	}).Matches(ctx)
	assert.Nil(t, err)
	assert.False(t, ok)
}

func TestOnProfile(t *testing.T) {
	t.Run("no property", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("spring.config.profiles").Return(false)
		ok, err := OnProfile("test").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("diff property", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("spring.config.profiles").Return(true)
		ctx.EXPECT().Prop("spring.config.profiles").Return("dev")
		ok, err := OnProfile("test").Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("same property", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("spring.config.profiles").Return(true)
		ctx.EXPECT().Prop("spring.config.profiles").Return("test")
		ok, err := OnProfile("test").Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("multi profiles and array profiles and empty token", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ctx.EXPECT().Has("spring.config.profiles").Return(true).Times(2)
		ctx.EXPECT().Prop("spring.config.profiles").Return("dev, test , prod,").Times(2)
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
		ctx2 := NewMockContext(ctrl)
		ctx2.EXPECT().Has("spring.config.profiles").Return(true)
		ctx2.EXPECT().Prop("spring.config.profiles").Return("")
		ctx2.EXPECT().Has("spring.config.profiles[0]").Return(true)
		ctx2.EXPECT().Prop("spring.config.profiles[0]").Return("dev")
		ctx2.EXPECT().Has("spring.config.profiles[1]").Return(true)
		ctx2.EXPECT().Prop("spring.config.profiles[1]").Return("local")
		ok, err = OnProfile("local").Matches(ctx2)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
}

func TestConditional(t *testing.T) {
	t.Run("ok && ", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := On(OK()).And().Matches(ctx)
		assert.Error(t, err, "no condition in last node")
		assert.False(t, ok)
	})
	t.Run("ok && !ok", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := On(OK()).And().On(Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("ok || ", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := On(OK()).Or().Matches(ctx)
		assert.Error(t, err, "no condition in last node")
		assert.False(t, ok)
	})
	t.Run("ok || !ok", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := On(OK()).Or().On(Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
}

func TestGroup(t *testing.T) {
	t.Run("ok && ", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := Group(And, OK()).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("ok && !ok", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := Group(And, OK(), Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.False(t, ok)
	})
	t.Run("ok || ", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := Group(Or, OK()).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("ok || !ok", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)
		ok, err := Group(Or, OK(), Not(OK())).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
	})
	t.Run("none and edge cases", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		ctx := NewMockContext(ctrl)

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
		ctx.EXPECT().Has("a").Return(true).AnyTimes()
		ctx.EXPECT().Prop("a").Return("3").Times(1)
		ok, err = OnProperty("a", HavingValue("go:$+1")).Matches(ctx)
		assert.Error(t, err, "doesn't return bool")
		assert.False(t, ok)

		ctx.EXPECT().Prop("a").Return("3").Times(1)
		ok, err = OnProperty("a", HavingValue("go:invalid === expr")).Matches(ctx)
		assert.NotNil(t, err)
		assert.False(t, ok)

		ctx.EXPECT().Prop("a").Return("abc").Times(1)
		ok, err = OnProperty("a", HavingValue("go:$<3")).Matches(ctx)
		assert.NotNil(t, err)
		assert.False(t, ok)

		ctx.EXPECT().Prop("a").Return("18446744073709551615").Times(1)
		ok, err = OnProperty("a", HavingValue("go:$ != 0")).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ctx.EXPECT().Prop("a").Return("3.14").Times(1)
		ok, err = OnProperty("a", HavingValue("go:$ > 3.0")).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		// OnExpression missing prop without def, val with def, compile error, runtime error, cache hit
		ctx.EXPECT().Has("absent").Return(false).AnyTimes()
		ok, err = OnExpression(`prop("absent") == "" && val("absent", "42") == 42`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)
		// Second evaluation hits compileExpr cache
		ok, err = OnExpression(`prop("absent") == "" && val("absent", "42") == 42`).Matches(ctx)
		assert.Nil(t, err)
		assert.True(t, ok)

		ok, err = OnExpression(`invalid ===`).Matches(ctx)
		assert.NotNil(t, err)
		assert.False(t, ok)

		ctx.EXPECT().Has("text").Return(true)
		ctx.EXPECT().Prop("text").Return("hello")
		ok, err = OnExpression(`val("text") < 5`).Matches(ctx)
		assert.NotNil(t, err)
		assert.False(t, ok)

		// OnProfile array form miss (reaches end of array)
		ctxArr := NewMockContext(ctrl)
		ctxArr.EXPECT().Has("spring.config.profiles").Return(true)
		ctxArr.EXPECT().Prop("spring.config.profiles").Return("")
		ctxArr.EXPECT().Has("spring.config.profiles[0]").Return(true)
		ctxArr.EXPECT().Prop("spring.config.profiles[0]").Return("dev")
		ctxArr.EXPECT().Has("spring.config.profiles[1]").Return(false)
		ok, err = OnProfile("prod").Matches(ctxArr)
		assert.Nil(t, err)
		assert.False(t, ok)

		// Group error propagation & Or all-false using MockCondition
		errCond := NewMockCondition(ctrl)
		errCond.EXPECT().Matches(ctx).Return(false, errors.New("cond boom")).Times(4)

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
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	bd := utils.NewMockBeanDefinition(ctrl)
	bd.EXPECT().ID().Return("pkg.Svc:main").AnyTimes()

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
