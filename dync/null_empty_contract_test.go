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
	"reflect"
	"testing"

	"go-spring.dev/spring/conf"
	"go-spring.dev/spring/internal/utils/assert"
)

// TestDynamicNullVsEmptyContract locks down dync.Properties behavior for YAML
// bare/null keys vs explicit empty strings across Refresh, Remove, and Set.
func TestDynamicNullVsEmptyContract(t *testing.T) {

	t.Run("Refresh transitions between null, explicit empty, value, and missing", func(t *testing.T) {
		p := New()
		initial, err := conf.Bytes([]byte("section:\nport: null\nlimit: \"\"\nname: null\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(initial))

		var cfg struct {
			Port  Int64  `value:"${port:=8080}"`
			Limit String `value:"${limit:=512MiB}"`
			Name  String `value:"${name:=fallback}"`
		}
		assert.Nil(t, p.BindValue(reflect.ValueOf(&cfg), conf.BindParam{}))
		assert.True(t, p.Has("section"))
		assert.Equal(t, cfg.Port.Value(), int64(8080))
		assert.Equal(t, cfg.Limit.Value(), "")
		assert.Equal(t, cfg.Name.Value(), "fallback")

		// null -> explicit "" overrides default; explicit "" -> null restores default.
		step2, err := conf.Bytes([]byte("section:\nport: 9090\nlimit: null\nname: \"\"\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(step2))
		assert.True(t, p.Has("section"))
		assert.Equal(t, cfg.Port.Value(), int64(9090))
		assert.Equal(t, cfg.Limit.Value(), "512MiB")
		assert.Equal(t, cfg.Name.Value(), "")

		// value -> null restores default; Set("limit", "") overrides default again.
		step3, err := conf.Bytes([]byte("section:\nport: null\nlimit: null\nname: null\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(step3))
		assert.Equal(t, cfg.Port.Value(), int64(8080))
		assert.Equal(t, cfg.Limit.Value(), "512MiB")
		assert.Equal(t, cfg.Name.Value(), "fallback")

		assert.Nil(t, p.Set("limit", ""))
		assert.Equal(t, cfg.Limit.Value(), "")
	})

	t.Run("unchanged null key does not trigger spurious OnRefresh calls", func(t *testing.T) {
		p := New()
		props1, err := conf.Bytes([]byte("bare:\nname: null\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(props1))

		custom := &countingCustomValue{}
		var param conf.BindParam
		assert.Nil(t, param.BindTag("${name:=fallback}", ""))
		assert.Nil(t, p.BindValue(reflect.ValueOf(custom), param))
		assert.Equal(t, custom.refreshes.Load(), int32(1))
		assert.Equal(t, custom.current, "fallback")

		// Re-refreshing with identical null keys must not re-invoke OnRefresh.
		props2, err := conf.Bytes([]byte("bare:\nname: null\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(props2))
		assert.Equal(t, custom.refreshes.Load(), int32(1))

		// Changing null -> explicit "" MUST trigger OnRefresh.
		props3, err := conf.Bytes([]byte("bare:\nname: \"\"\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(props3))
		assert.Equal(t, custom.refreshes.Load(), int32(2))
		assert.Equal(t, custom.current, "")
	})

	t.Run("Remove preserves null vs explicit empty semantics of surviving keys", func(t *testing.T) {
		p := New()
		props, err := conf.Bytes([]byte("keep_bare:\nkeep_null: null\nkeep_empty: \"\"\nremove_me:\n  a: 1\n  b: 2\n"), ".yaml")
		assert.Nil(t, err)
		assert.Nil(t, p.Refresh(props))

		assert.Nil(t, p.Remove("remove_me"))
		assert.False(t, p.Has("remove_me"))
		assert.False(t, p.Has("remove_me.a"))
		assert.True(t, p.Has("keep_bare"))
		assert.True(t, p.Has("keep_null"))
		assert.True(t, p.Has("keep_empty"))

		_, ok := p.Lookup("keep_bare")
		assert.False(t, ok)
		_, ok = p.Lookup("keep_null")
		assert.False(t, ok)
		val, ok := p.Lookup("keep_empty")
		assert.True(t, ok)
		assert.Equal(t, val, "")
	})
}
