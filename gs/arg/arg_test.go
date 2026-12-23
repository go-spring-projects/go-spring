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

package arg

import (
	"errors"
	"reflect"
	"testing"

	"go-spring.dev/spring/gs/cond"
	"go-spring.dev/spring/internal/utils/assert"
)

type fakeContext struct {
	bindFn    func(v reflect.Value, tag string) error
	wireFn    func(v reflect.Value, tag string) error
	matchesFn func(c cond.Condition) (bool, error)
}

func (f *fakeContext) Bind(v reflect.Value, tag string) error {
	if f.bindFn != nil {
		return f.bindFn(v, tag)
	}
	return errors.New("unexpected Bind call")
}

func (f *fakeContext) Wire(v reflect.Value, tag string) error {
	if f.wireFn != nil {
		return f.wireFn(v, tag)
	}
	return errors.New("unexpected Wire call")
}

func (f *fakeContext) Matches(c cond.Condition) (bool, error) {
	if f.matchesFn != nil {
		return f.matchesFn(c)
	}
	return false, errors.New("unexpected Matches call")
}

type fakeBeanDefinition struct {
	id string
}

func (b *fakeBeanDefinition) Type() reflect.Type   { return nil }
func (b *fakeBeanDefinition) Value() reflect.Value { return reflect.Value{} }
func (b *fakeBeanDefinition) Interface() any       { return nil }
func (b *fakeBeanDefinition) ID() string           { return b.id }
func (b *fakeBeanDefinition) BeanName() string     { return b.id }
func (b *fakeBeanDefinition) TypeName() string     { return b.id }
func (b *fakeBeanDefinition) Created() bool        { return false }
func (b *fakeBeanDefinition) Wired() bool          { return false }

func TestBind(t *testing.T) {

	t.Run("zero argument", func(t *testing.T) {
		ctx := &fakeContext{}
		fn := func() {}
		c, err := Bind(fn, []Arg{}, 1)
		if err != nil {
			t.Fatal(err)
		}
		values, err := c.Call(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, len(values), 0)
	})

	t.Run("one value argument", func(t *testing.T) {
		ctx := &fakeContext{}
		expectInt := 0
		fn := func(i int) {
			expectInt = i
		}
		c, err := Bind(fn, []Arg{
			Value(3),
		}, 1)
		if err != nil {
			t.Fatal(err)
		}
		values, err := c.Call(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, expectInt, 3)
		assert.Equal(t, len(values), 0)
	})

	t.Run("one ctx value argument", func(t *testing.T) {
		ctx := &fakeContext{
			bindFn: func(v reflect.Value, tag string) error {
				assert.Equal(t, tag, "${a.b.c}")
				v.SetInt(3)
				return nil
			},
		}
		expectInt := 0
		fn := func(i int) {
			expectInt = i
		}
		c, err := Bind(fn, []Arg{
			"${a.b.c}",
		}, 1)
		if err != nil {
			t.Fatal(err)
		}
		values, err := c.Call(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, expectInt, 3)
		assert.Equal(t, len(values), 0)
	})

	t.Run("one ctx named bean argument", func(t *testing.T) {
		type st struct {
			i int
		}
		ctx := &fakeContext{
			wireFn: func(v reflect.Value, tag string) error {
				assert.Equal(t, tag, "a")
				v.Set(reflect.ValueOf(&st{3}))
				return nil
			},
		}
		expectInt := 0
		fn := func(v *st) {
			expectInt = v.i
		}
		c, err := Bind(fn, []Arg{
			"a",
		}, 1)
		if err != nil {
			t.Fatal(err)
		}
		values, err := c.Call(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, expectInt, 3)
		assert.Equal(t, len(values), 0)
	})

	t.Run("one ctx unnamed bean argument", func(t *testing.T) {
		type st struct {
			i int
		}
		ctx := &fakeContext{
			wireFn: func(v reflect.Value, tag string) error {
				assert.Equal(t, tag, "")
				v.Set(reflect.ValueOf(&st{3}))
				return nil
			},
		}
		expectInt := 0
		fn := func(v *st) {
			expectInt = v.i
		}
		c, err := Bind(fn, []Arg{}, 1)
		if err != nil {
			t.Fatal(err)
		}
		values, err := c.Call(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, expectInt, 3)
		assert.Equal(t, len(values), 0)
	})

	t.Run("one ctx matches", func(t *testing.T) {
		ctx := &fakeContext{
			matchesFn: func(c cond.Condition) (bool, error) { return true, nil },
		}
		ok, err := ctx.Matches(cond.OK())
		assert.Nil(t, err)
		assert.True(t, ok)
	})

	t.Run("bind args", func(t *testing.T) {
		ctx := &fakeContext{}

		var expectValues = []any{
			0, 1, 2, 3, 4, 5, 6, nil,
		}

		var gotValues []any
		fn := func(r0 int, r1 int, r2 int, r3 int, r4 int, r5 int, r6 int, nilPtr *int) {
			gotValues = append(gotValues, r0, r1, r2, r3, r4, r5, r6, nil)
		}

		c, err := Bind(fn, []Arg{
			R0(Value(expectValues[0])),
			R1(Value(expectValues[1])),
			R2(Value(expectValues[2])),
			R3(Value(expectValues[3])),
			R4(Value(expectValues[4])),
			R5(Value(expectValues[5])),
			R6(Value(expectValues[6])),
			Index(7, Nil()),
		}, 1)
		assert.Nil(t, err)

		values, err := c.Call(ctx)
		if err != nil {
			t.Fatal(err)
		}

		assert.Equal(t, len(values), 0)
		assert.Equal(t, gotValues, expectValues)
	})

	t.Run("bind options", func(t *testing.T) {
		ctx := &fakeContext{}

		type options struct {
			name string
			age  int
		}

		type fnOption func(opts *options)

		var gotOpts = &options{}

		var optFn = func(option ...fnOption) {
			for _, op := range option {
				op(gotOpts)
			}
		}

		var withName = func(name string) fnOption {
			return func(opts *options) {
				opts.name = name
			}
		}

		var withAge = func(age int) fnOption {
			return func(opts *options) {
				opts.age = age
			}
		}

		c, err := Bind(optFn, []Arg{Option(withName, Value("spring")), Option(withAge, Value(18))}, 1)
		assert.Nil(t, err)

		values, err := c.Call(ctx)
		if err != nil {
			t.Fatal(err)
		}

		assert.Equal(t, len(values), 0)
		assert.Equal(t, gotOpts.name, "spring")
		assert.Equal(t, gotOpts.age, 18)
	})

	t.Run("option with condition and Provide and Parent and errors", func(t *testing.T) {
		var got []string
		optFn := func(opts ...string) { got = append(got, opts...) }
		makeOpt := func(s string) string { return s }

		c1 := cond.OnProperty("on")
		c2 := cond.OnProperty("off")
		ctx := &fakeContext{
			matchesFn: func(c cond.Condition) (bool, error) {
				return c == c1, nil
			},
		}

		cb, err := Bind(optFn, []Arg{
			Option(makeOpt, Value("on")).On(c1),
			Option(makeOpt, Value("off")).On(c2),
		}, 1)
		assert.Nil(t, err)
		_, err = cb.Call(ctx)
		assert.Nil(t, err)
		assert.Equal(t, got, []string{"on"})

		// Provide nested callable
		nested := Provide(func(a int) int { return a * 2 }, Value(21))
		var res int
		outer, err := Bind(func(v int) error {
			res = v
			return nil
		}, []Arg{nested}, 1)
		assert.Nil(t, err)
		_, err = outer.Call(ctx)
		assert.Nil(t, err)
		assert.Equal(t, res, 42)

		// Callable returning error
		errCb, err := Bind(func() (int, error) { return 0, errors.New("boom") }, nil, 1)
		assert.Nil(t, err)
		_, err = errCb.Call(ctx)
		assert.Error(t, err, "boom")

		// Arg / In / Parent inspection
		type svc struct{}
		methodCb, err := Bind(func(s *svc, n int) {}, []Arg{"", Value(1)}, 1)
		assert.Nil(t, err)
		a0, ok := methodCb.Arg(0)
		assert.True(t, ok)
		assert.Equal(t, a0, "")
		_, ok = methodCb.Arg(99)
		assert.False(t, ok)
		in0, ok := methodCb.In(0)
		assert.True(t, ok)
		assert.Equal(t, in0, reflect.TypeOf((*svc)(nil)))
		_, ok = methodCb.In(99)
		assert.False(t, ok)
		parent, ok := methodCb.Parent()
		assert.True(t, ok)
		assert.Equal(t, parent, reflect.TypeOf((*svc)(nil)))

		// Error cases in newArgList
		_, err = Bind(func() {}, []Arg{Value(1)}, 1)
		assert.Error(t, err, "function has no args")

		_, err = Bind(func(a int) {}, []Arg{Index(5, Value(1))}, 1)
		assert.Error(t, err, "exceeds max index")

		_, err = Bind(func(a, b int) {}, []Arg{R0(Value(1)), R0(Value(2))}, 1)
		assert.Error(t, err, "found same index 0")

		_, err = Bind(func(a, b int) {}, []Arg{R0(Value(1)), Value(2)}, 1)
		assert.Error(t, err, "must have or have no index")

		_, err = Bind(func(a int) {}, []Arg{Value(1), Value(2)}, 1)
		assert.Error(t, err, "exceeds max index")

		// Variadic non-option args (both 0 fixed args and >=1 fixed args)
		var varGot []string
		cbVar0, err := Bind(func(ss ...string) { varGot = ss }, []Arg{Value("a"), Value("b")}, 1)
		assert.Nil(t, err)
		_, err = cbVar0.Call(ctx)
		assert.Nil(t, err)
		assert.Equal(t, varGot, []string{"a", "b"})

		var varHead int
		cbVar1, err := Bind(func(n int, ss ...string) { varHead = n; varGot = ss }, []Arg{Value(9), Value("x"), Value("y")}, 1)
		assert.Nil(t, err)
		_, err = cbVar1.Call(ctx)
		assert.Nil(t, err)
		assert.Equal(t, varHead, 9)
		assert.Equal(t, varGot, []string{"x", "y"})

		// Mixed non-indexed then indexed, and second index out of bounds
		_, err = Bind(func(a, b int) {}, []Arg{Value(1), R1(Value(2))}, 1)
		assert.Error(t, err, "must have or have no index")
		_, err = Bind(func(a, b int) {}, []Arg{R0(Value(1)), Index(5, Value(2))}, 1)
		assert.Error(t, err, "exceeds max index")

		// Nested Callable returning error and returning 0 results
		nestedErr := Provide(func() (int, error) { return 0, errors.New("nested fail") })
		cbNestedErr, err := Bind(func(v int) {}, []Arg{nestedErr}, 1)
		assert.Nil(t, err)
		_, err = cbNestedErr.Call(ctx)
		assert.Error(t, err, "nested fail")

		nestedVoid := Provide(func() {})
		cbNestedVoid, err := Bind(func(v int) {}, []Arg{nestedVoid}, 1)
		assert.Nil(t, err)
		_, err = cbNestedVoid.Call(ctx)
		assert.Error(t, err, "no result returned")

		// BeanDefinition arg, default type selector arg, Parent() with BeanDefinition & non-bean receiver
		mockBD := &fakeBeanDefinition{id: "svc:primary"}
		ctx.wireFn = func(v reflect.Value, tag string) error {
			assert.Equal(t, tag, "svc:primary")
			v.Set(reflect.ValueOf(&svc{}))
			return nil
		}
		cbBD, err := Bind(func(s *svc) {}, []Arg{mockBD}, 1)
		assert.Nil(t, err)
		parentBD, ok := cbBD.Parent()
		assert.True(t, ok)
		assert.Equal(t, parentBD, mockBD)
		_, err = cbBD.Call(ctx)
		assert.Nil(t, err)

		cbNonBeanParent, err := Bind(func(n int) {}, []Arg{Value(1)}, 1)
		assert.Nil(t, err)
		_, ok = cbNonBeanParent.Parent()
		assert.False(t, ok)

		// Default type selector arg (non-string, non-BD) and Wire error
		ctx.wireFn = func(v reflect.Value, tag string) error {
			return errors.New("wire failed")
		}
		cbWireErr, err := Bind(func(s *svc) {}, []Arg{(*svc)(nil)}, 1)
		assert.Nil(t, err)
		_, err = cbWireErr.Call(ctx)
		assert.Error(t, err, "wire failed")

		// Empty tag on value type defaults to "${}" and Bind error propagation
		ctx.bindFn = func(v reflect.Value, tag string) error {
			assert.Equal(t, tag, "${}")
			return errors.New("bind failed")
		}
		cbBindErr, err := Bind(func(v int) {}, nil, 1)
		assert.Nil(t, err)
		_, err = cbBindErr.Call(ctx)
		assert.Error(t, err, "bind failed")

		// Unsupported parameter type (*int is neither value type nor bean receiver)
		cbBadType, err := Bind(func(p *int) {}, nil, 1)
		assert.Nil(t, err)
		_, err = cbBadType.Call(ctx)
		assert.Error(t, err, "error type \\*int")

		// Option invalid func panics, Bind nil func error, option condition error, option call error
		assert.Panic(t, func() { Option(nil) }, "invalid option func")
		assert.Panic(t, func() { Option("not-a-func") }, "invalid option func")
		assert.Panic(t, func() { Option(func() {}) }, "invalid option func")
		_, err = Bind(nil, nil, 1)
		assert.Error(t, err, "fn should be func type")

		cErr := cond.OnProperty("err")
		ctx.matchesFn = func(c cond.Condition) (bool, error) {
			return false, errors.New("cond err")
		}
		cbOptCondErr, err := Bind(optFn, []Arg{Option(makeOpt, Value("x")).On(cErr)}, 1)
		assert.Nil(t, err)
		_, err = cbOptCondErr.Call(ctx)
		assert.Error(t, err, "cond err")

		optErrMaker := func(s string) string { return s }
		ctx.bindFn = func(v reflect.Value, tag string) error {
			assert.Equal(t, tag, "${bad}")
			return errors.New("opt bind err")
		}
		cbOptCallErr, err := Bind(optFn, []Arg{Option(optErrMaker, "${bad}")}, 1)
		assert.Nil(t, err)
		_, err = cbOptCallErr.Call(ctx)
		assert.Error(t, err, "opt bind err")

		// Verify ArgError Error() and Unwrap() for both option and regular args
		var outerArgErr *ArgError
		assert.True(t, errors.As(err, &outerArgErr))
		assert.False(t, outerArgErr.IsOption)
		assert.True(t, outerArgErr.Unwrap() != nil)
		innerArgErr, ok := outerArgErr.Err.(*ArgError)
		assert.True(t, ok)
		assert.True(t, innerArgErr.IsOption)
		assert.Error(t, innerArgErr, "resolve option")
		assert.Error(t, outerArgErr, "resolve method bean")
	})
}
