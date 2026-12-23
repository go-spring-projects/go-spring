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

package assert

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"testing"
)

type fakeT struct {
	expected [][]any
	got      [][]any
}

type fakeTExpect struct {
	m *fakeT
}

func (m *fakeT) EXPECT() fakeTExpect { return fakeTExpect{m: m} }

func (e fakeTExpect) Error(args ...any) {
	if len(args) == 1 {
		if slice, ok := args[0].([]any); ok {
			e.m.expected = append(e.m.expected, slice)
			return
		}
	}
	e.m.expected = append(e.m.expected, args)
}

func (m *fakeT) Error(args ...any) { m.got = append(m.got, args) }
func (m *fakeT) Helper()           {}

func runCase(t *testing.T, f func(g *fakeT)) {
	t.Helper()
	g := &fakeT{}
	f(g)
	if len(g.got) != len(g.expected) {
		t.Fatalf("expected %d Error calls (%v), got %d (%v)", len(g.expected), g.expected, len(g.got), g.got)
	}
	for i := range g.expected {
		if !reflect.DeepEqual(g.got[i], g.expected[i]) {
			t.Fatalf("Error call #%d: got %v, expected %v", i, g.got[i], g.expected[i])
		}
	}
}

func TestTrue(t *testing.T) {
	runCase(t, func(g *fakeT) {
		True(g, true)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got false but expect true"})
		True(g, false)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got false but expect true; param (index=0)"})
		True(g, false, "param (index=0)")
	})
}

func TestFalse(t *testing.T) {
	runCase(t, func(g *fakeT) {
		False(g, false)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got true but expect false"})
		False(g, true)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got true but expect false; param (index=0)"})
		False(g, true, "param (index=0)")
	})
}

func TestNil(t *testing.T) {
	runCase(t, func(g *fakeT) {
		Nil(g, nil)
	})
	runCase(t, func(g *fakeT) {
		Nil(g, (*int)(nil))
	})
	runCase(t, func(g *fakeT) {
		var a []string
		Nil(g, a)
	})
	runCase(t, func(g *fakeT) {
		var m map[string]string
		Nil(g, m)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int) 3 but expect nil"})
		Nil(g, 3)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int) 3 but expect nil; param (index=0)"})
		Nil(g, 3, "param (index=0)")
	})
}

func TestNotNil(t *testing.T) {
	runCase(t, func(g *fakeT) {
		NotNil(g, 3)
	})
	runCase(t, func(g *fakeT) {
		a := make([]string, 0)
		NotNil(g, a)
	})
	runCase(t, func(g *fakeT) {
		m := make(map[string]string)
		NotNil(g, m)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got nil but expect not nil"})
		NotNil(g, nil)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got nil but expect not nil; param (index=0)"})
		NotNil(g, nil, "param (index=0)")
	})
}

func TestEqual(t *testing.T) {
	runCase(t, func(g *fakeT) {
		Equal(g, 0, 0)
	})
	runCase(t, func(g *fakeT) {
		Equal(g, []string{"a"}, []string{"a"})
	})
	runCase(t, func(g *fakeT) {
		Equal(g, struct {
			text string
		}{text: "a"}, struct {
			text string
		}{text: "a"})
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (struct { Text string }) {a} but expect (struct { Text string \"json:\\\"text\\\"\" }) {a}"})
		Equal(g, struct {
			Text string
		}{Text: "a"}, struct {
			Text string `json:"text"`
		}{Text: "a"})
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (struct { text string }) {a} but expect (struct { msg string }) {a}"})
		Equal(g, struct {
			text string
		}{text: "a"}, struct {
			msg string
		}{msg: "a"})
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int) 0 but expect (string) 0"})
		Equal(g, 0, "0")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int) 0 but expect (string) 0; param (index=0)"})
		Equal(g, 0, "0", "param (index=0)")
	})
}

func TestNotEqual(t *testing.T) {
	runCase(t, func(g *fakeT) {
		NotEqual(g, "0", 0)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got ([]string) [a] but expect not ([]string) [a]"})
		NotEqual(g, []string{"a"}, []string{"a"})
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (string) 0 but expect not (string) 0"})
		NotEqual(g, "0", "0")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (string) 0 but expect not (string) 0; param (index=0)"})
		NotEqual(g, "0", "0", "param (index=0)")
	})
}

func TestJsonEqual(t *testing.T) {
	runCase(t, func(g *fakeT) {
		JsonEqual(g, `{"a":0,"b":1}`, `{"b":1,"a":0}`)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"invalid character 'h' in literal true (expecting 'r')"})
		JsonEqual(g, `this is an error`, `[{"b":1},{"a":0}]`)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"invalid character 'h' in literal true (expecting 'r')"})
		JsonEqual(g, `{"a":0,"b":1}`, `this is an error`)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (string) {\"a\":0,\"b\":1} but expect (string) [{\"b\":1},{\"a\":0}]"})
		JsonEqual(g, `{"a":0,"b":1}`, `[{"b":1},{"a":0}]`)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (string) {\"a\":0} but expect (string) {\"a\":1}; param (index=0)"})
		JsonEqual(g, `{"a":0}`, `{"a":1}`, "param (index=0)")
	})
}

func TestSame(t *testing.T) {
	runCase(t, func(g *fakeT) {
		Same(g, "0", "0")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int) 0 but expect (string) 0"})
		Same(g, 0, "0")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int) 0 but expect (string) 0; param (index=0)"})
		Same(g, 0, "0", "param (index=0)")
	})
}

func TestNotSame(t *testing.T) {
	runCase(t, func(g *fakeT) {
		NotSame(g, "0", 0)
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"expect not (string) 0"})
		NotSame(g, "0", "0")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"expect not (string) 0; param (index=0)"})
		NotSame(g, "0", "0", "param (index=0)")
	})
}

func TestPanic(t *testing.T) {
	runCase(t, func(g *fakeT) {
		Panic(g, func() { panic("this is an error") }, "an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"did not panic"})
		Panic(g, func() {}, "an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"invalid pattern"})
		Panic(g, func() { panic("this is an error") }, "an error \\")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got \"there's no error\" which does not match \"an error\""})
		Panic(g, func() { panic("there's no error") }, "an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got \"there's no error\" which does not match \"an error\"; param (index=0)"})
		Panic(g, func() { panic("there's no error") }, "an error", "param (index=0)")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got \"there's no error\" which does not match \"an error\""})
		Panic(g, func() { panic(errors.New("there's no error")) }, "an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got \"there's no error\" which does not match \"an error\""})
		Panic(g, func() { panic(bytes.NewBufferString("there's no error")) }, "an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got \"[there's no error]\" which does not match \"an error\""})
		Panic(g, func() { panic([]string{"there's no error"}) }, "an error")
	})
}

func TestMatches(t *testing.T) {
	runCase(t, func(g *fakeT) {
		Matches(g, "this is an error", "this is an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"invalid pattern"})
		Matches(g, "this is an error", "an error \\")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got \"there's no error\" which does not match \"an error\""})
		Matches(g, "there's no error", "an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got \"there's no error\" which does not match \"an error\"; param (index=0)"})
		Matches(g, "there's no error", "an error", "param (index=0)")
	})
}

func TestError(t *testing.T) {
	runCase(t, func(g *fakeT) {
		Error(g, errors.New("this is an error"), "an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"invalid pattern"})
		Error(g, errors.New("there's no error"), "an error \\")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"expect not nil error"})
		Error(g, nil, "an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"expect not nil error; param (index=0)"})
		Error(g, nil, "an error", "param (index=0)")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got \"there's no error\" which does not match \"an error\""})
		Error(g, errors.New("there's no error"), "an error")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got \"there's no error\" which does not match \"an error\"; param (index=0)"})
		Error(g, errors.New("there's no error"), "an error", "param (index=0)")
	})
}

func TestTypeOf(t *testing.T) {
	runCase(t, func(g *fakeT) {
		TypeOf(g, new(int), (*int)(nil))
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got type (string) but expect type (fmt.Stringer)"})
		TypeOf(g, "string", (*fmt.Stringer)(nil))
	})
}

func TestImplements(t *testing.T) {
	runCase(t, func(g *fakeT) {
		Implements(g, errors.New("error"), (*error)(nil))
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"expect should be interface"})
		Implements(g, new(int), (*int)(nil))
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got type (*int) but expect type (io.Reader)"})
		Implements(g, new(int), (*io.Reader)(nil))
	})
}

func TestInSlice(t *testing.T) {
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"unsupported expect value (string) 1"})
		InSlice(g, 1, "1")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int) 1 is not in ([]string) [1]"})
		InSlice(g, 1, []string{"1"})
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int64) 1 is not in ([]int64) [3 2]"})
		InSlice(g, int64(1), []int64{3, 2})
	})
	runCase(t, func(g *fakeT) {
		InSlice(g, int64(1), []int64{3, 2, 1})
		InSlice(g, "1", []string{"3", "2", "1"})
	})
}

func TestNotInSlice(t *testing.T) {
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"unsupported expect value (string) 1"})
		NotInSlice(g, 1, "1")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got type (int) doesn't match expect type ([]string)"})
		NotInSlice(g, 1, []string{"1"})
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (string) 1 is in ([]string) [3 2 1]"})
		NotInSlice(g, "1", []string{"3", "2", "1"})
	})
	runCase(t, func(g *fakeT) {
		NotInSlice(g, int64(1), []int64{3, 2})
	})
}

func TestSubInSlice(t *testing.T) {
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"unsupported got value (int) 1"})
		SubInSlice(g, 1, "1")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"unsupported expect value (string) 1"})
		SubInSlice(g, []int{1}, "1")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got ([]int) [1] is not sub in ([]string) [1]"})
		SubInSlice(g, []int{1}, []string{"1"})
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got ([]int) [1] is not sub in ([]int) [3 2]"})
		SubInSlice(g, []int{1}, []int{3, 2})
	})
	runCase(t, func(g *fakeT) {
		SubInSlice(g, []int{1}, []int{3, 2, 1})
		SubInSlice(g, []string{"1"}, []string{"3", "2", "1"})
	})
}

func TestInMapKeys(t *testing.T) {
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"unsupported expect value (string) 1"})
		InMapKeys(g, 1, "1")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int) 1 is not in keys of (map[string]string) map[1:1]"})
		InMapKeys(g, 1, map[string]string{"1": "1"})
	})
	runCase(t, func(g *fakeT) {
		InMapKeys(g, int64(1), map[int64]int64{3: 1, 2: 2, 1: 3})
		InMapKeys(g, "1", map[string]string{"3": "1", "2": "2", "1": "3"})
	})
}

func TestInMapValues(t *testing.T) {
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"unsupported expect value (string) 1"})
		InMapValues(g, 1, "1")
	})
	runCase(t, func(g *fakeT) {
		g.EXPECT().Error([]any{"got (int) 1 is not in values of (map[string]string) map[1:1]"})
		InMapValues(g, 1, map[string]string{"1": "1"})
	})
	runCase(t, func(g *fakeT) {
		InMapValues(g, int64(1), map[int64]int64{3: 1, 2: 2, 1: 3})
		InMapValues(g, "1", map[string]string{"3": "1", "2": "2", "1": "3"})
	})
}
