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

package conf

import (
	"testing"
	"time"

	"go-spring.dev/spring/internal/utils/assert"
)

// TestYAMLPresenceAndNullVsEmptyContract locks down the core configuration contract:
//  1. Any configured YAML key (bare section `k:`, commented-out section, `k: null`,
//     `k: ~`, `k: {}`, `k: []`, `k: ""`) MUST exist (`Has(k) == true`, present in `Keys()`).
//  2. Null / bare / empty-container keys return Lookup(k) == ("", false) so scalar
//     defaults (`${port:=8080}`) and `Get(k, Def(...))` fall back to the default without
//     failing type parsing, while binding without a default resolves to "".
//  3. Explicit empty strings (`k: ""`, single-quoted empty string, `Set(k, "")`) return
//     Lookup(k) == ("", true) and override defaults (`${limit:=512MiB}` -> "").
//  4. Merging across files/maps preserves null vs explicit empty semantics and supports
//     bidirectionally promoting/preserving sections.
func TestYAMLPresenceAndNullVsEmptyContract(t *testing.T) {

	t.Run("presence of bare, commented, null, empty-container, and empty-string keys", func(t *testing.T) {
		doc := `
bare_section:
commented_section:
  # child_a: 1
  # child_b: true
explicit_null: null
tilde_null: ~
empty_map: {}
empty_slice: []
double_empty: ""
single_empty: ''
nested:
  level1:
    level2:
# completely_commented:
`
		p, err := Bytes([]byte(doc), ".yaml")
		assert.Nil(t, err)

		presentKeys := []string{
			"bare_section",
			"commented_section",
			"explicit_null",
			"tilde_null",
			"empty_map",
			"empty_slice",
			"double_empty",
			"single_empty",
			"nested",
			"nested.level1",
			"nested.level1.level2",
		}
		for _, key := range presentKeys {
			assert.True(t, p.Has(key), "expected key %q to exist", key)
		}
		assert.False(t, p.Has("completely_commented"))
		assert.False(t, p.Has("never_configured"))

		// Null / bare / empty-container keys: Has=true, Lookup=("", false)
		for _, key := range []string{
			"bare_section",
			"commented_section",
			"explicit_null",
			"tilde_null",
			"empty_map",
			"empty_slice",
			"nested.level1.level2",
		} {
			val, ok := p.Lookup(key)
			assert.False(t, ok, "expected Lookup(%q) to be false for null/empty-container key", key)
			assert.Equal(t, val, "")
			assert.Equal(t, p.Get(key, Def("fallback")), "fallback")
		}

		// Explicit empty string keys: Has=true, Lookup=("", true)
		for _, key := range []string{"double_empty", "single_empty"} {
			val, ok := p.Lookup(key)
			assert.True(t, ok, "expected Lookup(%q) to be true for explicit empty string", key)
			assert.Equal(t, val, "")
			assert.Equal(t, p.Get(key, Def("fallback")), "")
		}

		// Copy must preserve both null and explicit empty string markers.
		cp := p.Copy()
		assert.True(t, cp.Has("bare_section"))
		_, ok := cp.Lookup("bare_section")
		assert.False(t, ok)
		val, ok := cp.Lookup("double_empty")
		assert.True(t, ok)
		assert.Equal(t, val, "")
	})

	t.Run("scalar binding defaults with null/bare vs explicit empty string", func(t *testing.T) {
		doc := `
port:
flag: null
ttl: ~
name_bare:
name_null: null
name_empty: ""
required_bare_str:
required_empty_str: ""
`
		p, err := Bytes([]byte(doc), ".yaml")
		assert.Nil(t, err)

		var cfg struct {
			Port             int           `value:"${port:=8080}"`
			Flag             bool          `value:"${flag:=true}"`
			TTL              time.Duration `value:"${ttl:=5s}"`
			NameBare         string        `value:"${name_bare:=default-bare}"`
			NameNull         string        `value:"${name_null:=default-null}"`
			NameEmpty        string        `value:"${name_empty:=default-empty}"`
			RequiredBareStr  string        `value:"${required_bare_str}"`
			RequiredEmptyStr string        `value:"${required_empty_str}"`
		}
		assert.Nil(t, p.Bind(&cfg))
		assert.Equal(t, cfg.Port, 8080)
		assert.Equal(t, cfg.Flag, true)
		assert.Equal(t, cfg.TTL, 5*time.Second)
		assert.Equal(t, cfg.NameBare, "default-bare")
		assert.Equal(t, cfg.NameNull, "default-null")
		assert.Equal(t, cfg.NameEmpty, "")
		assert.Equal(t, cfg.RequiredBareStr, "")
		assert.Equal(t, cfg.RequiredEmptyStr, "")
	})

	t.Run("struct, map, and slice binding on empty and null YAML sections", func(t *testing.T) {
		doc := `
validator:
  # user-input-turned-off: false
  # max-len: 100
labels:
  a: foo
  b: ""
  c:
  d: null
empty_labels:
empty_labels_map: {}
items_bare:
items_null: null
items_empty_arr: []
items_empty_str: ""
items_with_null:
  - a
  - null
  - ""
  - b
`
		p, err := Bytes([]byte(doc), ".yaml")
		assert.Nil(t, err)

		type validatorCfg struct {
			Disabled bool     `value:"${user-input-turned-off:=false}"`
			MaxLen   int      `value:"${max-len:=100}"`
			Rules    []string `value:"${rules:=}"`
		}
		var cfg struct {
			Validator      validatorCfg      `value:"${validator}"`
			Labels         map[string]string `value:"${labels}"`
			EmptyLabels    map[string]string `value:"${empty_labels}"`
			EmptyLabelsMap map[string]string `value:"${empty_labels_map}"`
			ItemsBare      []string          `value:"${items_bare}"`
			ItemsNull      []string          `value:"${items_null}"`
			ItemsEmptyArr  []string          `value:"${items_empty_arr}"`
			ItemsEmptyStr  []string          `value:"${items_empty_str}"`
			ItemsWithNull  []string          `value:"${items_with_null}"`
		}
		assert.Nil(t, p.Bind(&cfg))
		assert.Equal(t, cfg.Validator.Disabled, false)
		assert.Equal(t, cfg.Validator.MaxLen, 100)
		assert.Equal(t, cfg.Validator.Rules, []string{})
		assert.Equal(t, cfg.Labels, map[string]string{"a": "foo", "b": "", "c": "", "d": ""})
		assert.Equal(t, cfg.EmptyLabels, map[string]string{})
		assert.Equal(t, cfg.EmptyLabelsMap, map[string]string{})
		assert.Equal(t, cfg.ItemsBare, []string{})
		assert.Equal(t, cfg.ItemsNull, []string{})
		assert.Equal(t, cfg.ItemsEmptyArr, []string{})
		assert.Equal(t, cfg.ItemsEmptyStr, []string{})
		assert.Equal(t, cfg.ItemsWithNull, []string{"a", "", "", "b"})
	})

	t.Run("state transitions across merges: null, explicit empty, value, map, array", func(t *testing.T) {
		base, err := Bytes([]byte(`
promote_map:
keep_map:
  cpu: 85
keep_arr:
  - x
  - y
val_to_null: 8080
val_to_empty: 512MiB
null_to_empty: null
empty_to_null: ""
`), ".yaml")
		assert.Nil(t, err)

		overlayYAML := `
promote_map:
  path: /metrics
keep_map:
keep_arr:
val_to_null: null
val_to_empty: ""
null_to_empty: ""
empty_to_null: null
`
		assert.Nil(t, base.Bytes([]byte(overlayYAML), ".yaml"))

		// Bare promoted to map.
		assert.True(t, base.Has("promote_map"))
		assert.Equal(t, base.Get("promote_map.path"), "/metrics")
		// Populated map/array preserved when overlaid with bare/null.
		assert.Equal(t, base.Get("keep_map.cpu"), "85")
		assert.Equal(t, base.Get("keep_arr[0]"), "x")
		assert.Equal(t, base.Get("keep_arr[1]"), "y")
		// Value -> null resets to null (Has=true, Lookup=false, default applies).
		assert.True(t, base.Has("val_to_null"))
		_, ok := base.Lookup("val_to_null")
		assert.False(t, ok)
		assert.Equal(t, base.Get("val_to_null", Def("9090")), "9090")
		// Value -> "" becomes explicit empty string (Has=true, Lookup=true, overrides default).
		val, ok := base.Lookup("val_to_empty")
		assert.True(t, ok)
		assert.Equal(t, val, "")
		assert.Equal(t, base.Get("val_to_empty", Def("1GiB")), "")
		// null -> "" becomes explicit empty string.
		val, ok = base.Lookup("null_to_empty")
		assert.True(t, ok)
		assert.Equal(t, val, "")
		assert.Equal(t, base.Get("null_to_empty", Def("fallback")), "")
		// "" -> null resets to null (falls back to default).
		assert.True(t, base.Has("empty_to_null"))
		_, ok = base.Lookup("empty_to_null")
		assert.False(t, ok)
		assert.Equal(t, base.Get("empty_to_null", Def("fallback")), "fallback")
	})

	t.Run("Set(key, nil) vs Set(key, empty string) and TOML/Properties consistency", func(t *testing.T) {
		p := New()
		assert.Nil(t, p.Set("nil_key", nil))
		assert.Nil(t, p.Set("empty_key", ""))
		assert.True(t, p.Has("nil_key"))
		assert.True(t, p.Has("empty_key"))
		_, ok := p.Lookup("nil_key")
		assert.False(t, ok)
		val, ok := p.Lookup("empty_key")
		assert.True(t, ok)
		assert.Equal(t, val, "")

		// TOML empty table exists as null-like section; TOML empty string is explicit "".
		tp, err := Bytes([]byte("[prometheus]\nlimit = \"\"\n"), ".toml")
		assert.Nil(t, err)
		assert.True(t, tp.Has("prometheus"))
		assert.True(t, tp.Has("prometheus.limit"))
		val, ok = tp.Lookup("prometheus.limit")
		assert.True(t, ok)
		assert.Equal(t, val, "")

		// Java .properties empty key= exists as explicit "".
		pp, err := Bytes([]byte("prometheus=\n"), ".properties")
		assert.Nil(t, err)
		assert.True(t, pp.Has("prometheus"))
		val, ok = pp.Lookup("prometheus")
		assert.True(t, ok)
		assert.Equal(t, val, "")

		// SetNull error propagation (invalid key / value-vs-map conflict).
		assert.Nil(t, p.Set("scalar", "v"))
		assert.Error(t, p.Set("scalar.child", nil), "property 'scalar' is a value")
	})
}
