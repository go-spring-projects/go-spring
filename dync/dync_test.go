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

package dync

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-spring.dev/spring/conf"
	"go-spring.dev/spring/internal/utils/assert"
)

func TestProperties(t *testing.T) {
	p := New()
	m := map[string]any{
		"a": 123,
		"b": map[string]any{
			"c": []int{1, 2, 3},
		},
	}
	err := p.Refresh(assert.Must(conf.Map(m)))
	assert.Nil(t, err)
	assert.Equal(t, p.Keys(), []string{"a", "b.c[0]", "b.c[1]", "b.c[2]"})
	assert.False(t, p.Has("c"))
	assert.True(t, p.Has("b.c"))
	assert.Equal(t, p.Get("a"), "123")
	assert.Equal(t, p.Get("d", conf.Def("456")), "456")
	s, err := p.Resolve("a=${a}")
	assert.Nil(t, err)
	assert.Equal(t, s, "a=123")
	var b struct {
		C []int `value:"${c}"`
	}
	err = p.Bind(&b, conf.Key("b"))
	assert.Nil(t, err)
	assert.Equal(t, b.C, []int{1, 2, 3})
}

type Config struct {
	Int   Int64               `value:"${int:=3}" expr:"$<6"`
	Float Float64             `value:"${float:=1.2}"`
	Map   Map[string, string] `value:"${map:=}"`
	Slice Array[string]       `value:"${slice:=}"`
}

func newTest() (*Properties, *Config, error) {
	p := New()
	cfg := new(Config)
	cfg.Slice.Store(make([]string, 0))
	cfg.Map.Store(make(map[string]string))
	err := p.BindValue(reflect.ValueOf(cfg), conf.BindParam{})
	if err != nil {
		return nil, nil, err
	}
	return p, cfg, nil
}

func TestDynamic(t *testing.T) {

	t.Run("default & success", func(t *testing.T) {
		p, cfg, err := newTest()
		assert.Nil(t, err)
		b, _ := json.Marshal(cfg)
		assert.Equal(t, string(b), `{"Int":3,"Float":1.2,"Map":{},"Slice":[]}`)

		err = p.Refresh(assert.Must(conf.Map(map[string]any{
			"int":   1,
			"float": 5.4,
		})))
		assert.Nil(t, err)
		b, _ = json.Marshal(cfg)
		assert.Equal(t, string(b), `{"Int":1,"Float":5.4,"Map":{},"Slice":[]}`)

		err = p.Refresh(assert.Must(conf.Map(map[string]any{
			"int": 2,
		})))
		assert.Nil(t, err)
		b, _ = json.Marshal(cfg)
		assert.Equal(t, string(b), `{"Int":2,"Float":1.2,"Map":{},"Slice":[]}`)
	})

	t.Run("validate error", func(t *testing.T) {
		p, _, _ := newTest()
		err := p.Refresh(assert.Must(conf.Map(map[string]any{
			"int": 9,
		})))
		assert.Error(t, err, "validate failed on \"\\$<6\" for value 9")
		err = p.Refresh(assert.Must(conf.Map(map[string]any{
			"int": "abc.123",
		})))
		assert.Error(t, err, "parsing \\\"abc.123\\\": invalid syntax")
	})

	t.Run("bind value error", func(t *testing.T) {
		p := New()
		err := p.Refresh(assert.Must(conf.Map(map[string]any{
			"int": "abc.123",
		})))
		assert.Nil(t, err)

		cfg := new(Config)
		cfg.Slice.Store(make([]string, 0))
		cfg.Map.Store(make(map[string]string))
		err = p.BindValue(reflect.ValueOf(cfg), conf.BindParam{})
		assert.Error(t, err, "parsing \\\"abc.123\\\": invalid syntax")

		var param conf.BindParam
		_ = param.BindTag("${int}", "")
		err = p.BindValue(reflect.ValueOf(new(Int64)), param)
		assert.Error(t, err, "parsing \\\"abc.123\\\": invalid syntax")

		err = p.Refresh(assert.Must(conf.Map(map[string]any{
			"int": 123,
		})))
		assert.Nil(t, err)
		err = p.BindValue(reflect.ValueOf(new(Int64)), param)
		assert.Nil(t, err)
	})

	t.Run("set value error", func(t *testing.T) {
		p, cfg, err := newTest()
		assert.Nil(t, err)
		b, _ := json.Marshal(cfg)
		assert.Equal(t, string(b), `{"Int":3,"Float":1.2,"Map":{},"Slice":[]}`)

		err = p.Set("map.name", "jok")
		assert.Nil(t, err)

		name, exists := cfg.Map.Value()["name"]
		assert.True(t, exists)
		assert.Equal(t, name, "jok")

		err = p.Set("map.name[", "jok")
		assert.Error(t, err, `invalid key \'map\.name\[\'`)

		err = p.Remove("map.name")
		assert.Nil(t, err)

		_, exists = cfg.Map.Value()["name"]
		assert.False(t, exists)
	})

	t.Run("all dynamic types store and marshal", func(t *testing.T) {
		var b Bool
		b.Store(true)
		assert.True(t, b.Value())

		var i32 Int32
		i32.Store(-32)
		assert.Equal(t, i32.Value(), int32(-32))

		var i64 Int64
		i64.Store(-64)
		assert.Equal(t, i64.Value(), int64(-64))

		var u32 Uint32
		u32.Store(32)
		assert.Equal(t, u32.Value(), uint32(32))

		var u64 Uint64
		u64.Store(64)
		assert.Equal(t, u64.Value(), uint64(64))

		var f32 Float32
		f32.Store(1.5)
		assert.Equal(t, f32.Value(), float32(1.5))

		var f64 Float64
		f64.Store(2.5)
		assert.Equal(t, f64.Value(), float64(2.5))

		var s String
		assert.Equal(t, s.Value(), "")
		s.Store("hello")
		assert.Equal(t, s.Value(), "hello")

		var d Duration
		d.Store(5 * time.Second)
		assert.Equal(t, d.Value(), 5*time.Second)

		var tm Time
		assert.True(t, tm.Value().IsZero())
		now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		tm.Store(now)
		assert.Equal(t, tm.Value(), now)

		type custom struct{ X int }
		var v Value[custom]
		assert.Nil(t, v.Value())
		v.Store(&custom{X: 7})
		assert.Equal(t, v.Value().X, 7)
		jb, err := json.Marshal(&v)
		assert.Nil(t, err)
		assert.Equal(t, string(jb), `{"X":7}`)
	})

	t.Run("rollback on failed refresh and set", func(t *testing.T) {
		p, cfg, err := newTest()
		assert.Nil(t, err)
		assert.Nil(t, p.Set("int", "4"))
		assert.Nil(t, p.Set("float", "2.5"))

		// Refresh fails validation on int=9; float and properties snapshot must stay rolled back.
		err = p.Refresh(assert.Must(conf.Map(map[string]any{
			"int":   9,
			"float": 9.9,
		})))
		assert.Error(t, err, "validate failed")
		assert.Equal(t, cfg.Int.Value(), int64(4))
		assert.Equal(t, cfg.Float.Value(), 2.5)
		assert.Equal(t, p.Get("int"), "4")
		assert.Equal(t, p.Get("float"), "2.5")

		// Set fails validation on int=9; properties snapshot stays at "4".
		err = p.Set("int", "9")
		assert.Error(t, err, "validate failed")
		assert.Equal(t, cfg.Int.Value(), int64(4))
		assert.Equal(t, p.Get("int"), "4")
	})

	t.Run("unchanged fields not refreshed, placeholder and root refresh work", func(t *testing.T) {
		p := New()
		assert.Nil(t, p.Refresh(assert.Must(conf.Map(map[string]any{
			"base":   "v1",
			"target": "${base}",
			"other":  "x",
		}))))

		var target String
		var param conf.BindParam
		assert.Nil(t, param.BindTag("${target}", ""))
		assert.Nil(t, p.BindValue(reflect.ValueOf(&target), param))
		assert.Equal(t, target.Value(), "v1")

		// Updating indirect referenced key "base" refreshes "target".
		assert.Nil(t, p.Set("base", "v2"))
		assert.Equal(t, target.Value(), "v2")

		// Root-bound struct refreshes when any child key updates.
		type rootCfg struct {
			Base string `value:"${base}"`
		}
		var rootVal Value[rootCfg]
		var rootParam conf.BindParam
		assert.Nil(t, rootParam.BindTag("${}", ""))
		assert.Nil(t, p.BindValue(reflect.ValueOf(&rootVal), rootParam))
		assert.Equal(t, rootVal.Value().Base, "v2")

		assert.Nil(t, p.Set("base", "v3"))
		assert.Equal(t, rootVal.Value().Base, "v3")

		// Non-root dync.Value[Struct] whose inner struct field default tag references ${global.host}
		type subCfg struct {
			Host string `value:"${host:=${global.host}}"`
		}
		assert.Nil(t, p.Set("global.host", "h1.local"))
		var subVal Value[subCfg]
		var subParam conf.BindParam
		assert.Nil(t, subParam.BindTag("${sub}", ""))
		assert.Nil(t, p.BindValue(reflect.ValueOf(&subVal), subParam))
		assert.Equal(t, subVal.Value().Host, "h1.local")

		assert.Nil(t, p.Set("global.host", "h2.local"))
		assert.Equal(t, subVal.Value().Host, "h2.local")
	})

	t.Run("custom conf.Value only refreshes on actual change and rolls back on error", func(t *testing.T) {
		p := New()
		assert.Nil(t, p.Refresh(assert.Must(conf.Map(map[string]any{
			"a": "1",
			"b": "1",
		}))))

		va := &countingCustomValue{}
		vb := &countingCustomValue{failOn: "bad"}

		var pa, pb conf.BindParam
		assert.Nil(t, pa.BindTag("${a}", ""))
		assert.Nil(t, pb.BindTag("${b}", ""))
		assert.Nil(t, p.BindValue(reflect.ValueOf(va), pa))
		assert.Nil(t, p.BindValue(reflect.ValueOf(vb), pb))
		assert.Equal(t, va.refreshes.Load(), int32(1))
		assert.Equal(t, vb.refreshes.Load(), int32(1))

		// Changing only "a" must NOT trigger refresh on "b".
		assert.Nil(t, p.Refresh(assert.Must(conf.Map(map[string]any{
			"a": "2",
			"b": "1",
		}))))
		assert.Equal(t, va.refreshes.Load(), int32(2))
		assert.Equal(t, vb.refreshes.Load(), int32(1))

		// Failing custom value "b" rolls back "a" and properties snapshot.
		err := p.Refresh(assert.Must(conf.Map(map[string]any{
			"a": "3",
			"b": "bad",
		})))
		assert.Error(t, err, "custom fail")
		assert.Equal(t, va.current, "2")
		assert.Equal(t, p.Get("a"), "2")
		assert.Equal(t, p.Get("b"), "1")
	})

	t.Run("concurrent Set and Get have no lost updates or races", func(t *testing.T) {
		p := New()
		const workers = 16
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				k := fmt.Sprintf("k%d", idx)
				v := fmt.Sprintf("v%d", idx)
				assert.Nil(t, p.Set(k, v))
				_ = p.Get(k)
				_, _ = p.Lookup(k)
			}(i)
		}
		wg.Wait()

		for i := 0; i < workers; i++ {
			k := fmt.Sprintf("k%d", i)
			v := fmt.Sprintf("v%d", i)
			assert.Equal(t, p.Get(k), v)
		}
	})

	t.Run("Refresh copies caller Properties and handles nil safely", func(t *testing.T) {
		p := New()
		src := conf.New()
		assert.Nil(t, src.Set("a", "v1"))
		assert.Nil(t, p.Refresh(src))

		// Mutating caller's src after Refresh must not affect p's snapshot.
		assert.Nil(t, src.Set("a", "mutated"))
		assert.Equal(t, p.Get("a"), "v1")

		// Refresh(nil) resets to empty properties without panicking.
		assert.Nil(t, p.Refresh(nil))
		assert.False(t, p.Has("a"))
	})

	t.Run("BindValue rolls back partial fields on struct bind error", func(t *testing.T) {
		p := New()
		assert.Nil(t, p.Set("ok", "hello"))
		assert.Nil(t, p.Set("bad", "not-an-int"))

		type partial struct {
			Good String `value:"${ok}"`
			Bad  int    `value:"${bad}"`
		}
		var s partial
		err := p.BindValue(reflect.ValueOf(&s), conf.BindParam{})
		assert.NotNil(t, err)

		// Removing "ok" must succeed because Good was NOT left orphaned in p.fields.
		assert.Nil(t, p.Remove("ok"))
	})

	t.Run("null keys preserved across Remove and diffed cleanly in Refresh", func(t *testing.T) {
		p := New()
		initProps, err := conf.Bytes([]byte("prometheus:\nport: null\nother: v1\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(initProps))

		var cfg struct {
			Port Int64 `value:"${port:=8080}"`
		}
		assert.Nil(t, p.BindValue(reflect.ValueOf(&cfg), conf.BindParam{}))
		assert.Equal(t, cfg.Port.Value(), int64(8080))
		assert.True(t, p.Has("prometheus"))

		// Remove unrelated key keeps null keys as null (port still uses default, prometheus still Has=true).
		assert.Nil(t, p.Remove("other"))
		assert.True(t, p.Has("prometheus"))
		_, ok := p.Lookup("port")
		assert.False(t, ok)
		assert.Equal(t, cfg.Port.Value(), int64(8080))

		// Refresh setting port to 9090 updates bound value, then back to null restores default 8080.
		p2, err := conf.Bytes([]byte("prometheus:\nport: 9090\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(p2))
		assert.Equal(t, cfg.Port.Value(), int64(9090))

		p3, err := conf.Bytes([]byte("prometheus:\nport: null\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(p3))
		assert.Equal(t, cfg.Port.Value(), int64(8080))
	})

}

type countingCustomValue struct {
	refreshes atomic.Int32
	failOn    string
	current   string
}

func (c *countingCustomValue) OnRefresh(p *conf.Properties, param conf.BindParam) error {
	c.refreshes.Add(1)
	var s string
	if err := p.Bind(&s, conf.Param(param)); err != nil {
		return err
	}
	if c.failOn != "" && s == c.failOn {
		return errors.New("custom fail")
	}
	c.current = s
	return nil
}
