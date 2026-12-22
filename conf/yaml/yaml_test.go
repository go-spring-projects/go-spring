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

package yaml

import (
	"strings"
	"testing"

	"go-spring.dev/spring/internal/utils/assert"
)

func TestRead(t *testing.T) {

	t.Run("error", func(t *testing.T) {
		_, err := Read([]byte(`
			string=abc
		`))
		assert.NotNil(t, err)
	})

	t.Run("basic type", func(t *testing.T) {
		str := `
			bool: false
			int: 3
			float: 3.0
			string1: "3"
			string2: hello
			date: 2018-02-17
			time: 2018-02-17T15:02:31+08:00
		`
		str = strings.ReplaceAll(str, "\t", "  ")
		r, err := Read([]byte(str))
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, r, map[string]interface{}{
			"bool":    false,
			"int":     3,
			"float":   3.0,
			"string1": "3",
			"string2": "hello",
			"date":    "2018-02-17",
			"time":    "2018-02-17T15:02:31+08:00",
		})
	})

	t.Run("map", func(t *testing.T) {
		str := `
			map:
				bool: false
				int: 3
				float: 3.0
				string: hello
		`
		str = strings.ReplaceAll(str, "\t", "  ")
		r, err := Read([]byte(str))
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, r, map[string]interface{}{
			"map": map[string]interface{}{
				"bool":   false,
				"float":  3.0,
				"int":    3,
				"string": "hello",
			},
		})
	})

	t.Run("array struct", func(t *testing.T) {
		str := `
			array:
				-
					bool: false
					int: 3
					float: 3.0
					string: hello
				-
					bool: true
					int: 20
					float: 0.2
					string: hello
		`
		str = strings.ReplaceAll(str, "\t", "  ")
		r, err := Read([]byte(str))
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, r, map[string]interface{}{
			"array": []interface{}{
				map[string]interface{}{
					"bool":   false,
					"int":    3,
					"float":  3.0,
					"string": "hello",
				},
				map[string]interface{}{
					"bool":   true,
					"int":    20,
					"float":  0.2,
					"string": "hello",
				},
			},
		})
	})

	t.Run("map struct", func(t *testing.T) {
		str := `
			map:
				k1:
					bool: false
					int: 3
					float: 3.0
					string: hello
				k2:
					bool: true
					int: 20
					float: 0.2
					string: hello
		`
		str = strings.ReplaceAll(str, "\t", "  ")
		r, err := Read([]byte(str))
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, r, map[string]interface{}{
			"map": map[string]interface{}{
				"k1": map[string]interface{}{
					"bool":   false,
					"int":    3,
					"float":  3.0,
					"string": "hello",
				},
				"k2": map[string]interface{}{
					"bool":   true,
					"int":    20,
					"float":  0.2,
					"string": "hello",
				},
			},
		})
	})

	t.Run("empty array & map", func(t *testing.T) {
		str := `
			array: []
			map: {}
		`
		str = strings.ReplaceAll(str, "\t", "  ")
		r, err := Read([]byte(str))
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, r, map[string]interface{}{
			"array": []interface{}{},
			"map":   map[string]interface{}{},
		})
	})

	t.Run("empty document and alias", func(t *testing.T) {
		r, err := Read([]byte(""))
		assert.Nil(t, err)
		assert.Equal(t, r, map[string]interface{}{})

		str := `
base: &base
  host: localhost
  port: 3306
db: *base
`
		r, err = Read([]byte(str))
		assert.Nil(t, err)
		assert.Equal(t, r, map[string]interface{}{
			"base": map[string]interface{}{
				"host": "localhost",
				"port": 3306,
			},
			"db": map[string]interface{}{
				"host": "localhost",
				"port": 3306,
			},
		})

		_, err = Read([]byte("a: [1, 2"))
		assert.NotNil(t, err)
	})

	t.Run("merge key, null doc, alias key, null value, circular alias", func(t *testing.T) {
		// null / document-only YAML returns empty map
		for _, doc := range []string{"---", "null", "~", "---\nnull\n"} {
			r, err := Read([]byte(doc))
			assert.Nil(t, err)
			assert.Equal(t, r, map[string]interface{}{})
		}

		// merge key << and alias map key and null vs empty string
		str := `
base: &base
  host: localhost
  port: 3306
extra: &extra
  timeout: 5s
key_anchor: &mykey dynamic_key
svc:
  <<: [*base, *extra]
  port: 5432
  *mykey: val
  empty_str: ""
  null_val: null
  bare_null:
`
		r, err := Read([]byte(str))
		assert.Nil(t, err)
		svc := r["svc"].(map[string]interface{})
		assert.Equal(t, svc["host"], "localhost")
		assert.Equal(t, svc["port"], 5432)
		assert.Equal(t, svc["timeout"], "5s")
		assert.Equal(t, svc["dynamic_key"], "val")
		assert.Equal(t, svc["empty_str"], "")
		_, hasNull := svc["null_val"]
		assert.False(t, hasNull)
		_, hasBareNull := svc["bare_null"]
		assert.False(t, hasBareNull)

		// circular alias returns error without stack overflow
		_, err = Read([]byte("a: &a [*a]\n"))
		assert.Error(t, err, "circular alias")

		// non-mapping root (sequence) returns decode error
		_, err = Read([]byte("- a\n- b\n"))
		assert.NotNil(t, err)

		// repeated non-circular alias hits visited memoization
		r, err = Read([]byte("base: &base\n  t: 2020-01-01\nlist:\n  - *base\n  - *base\n"))
		assert.Nil(t, err)
		list := r["list"].([]interface{})
		assert.Equal(t, len(list), 2)
		assert.Equal(t, list[0].(map[string]interface{})["t"], "2020-01-01")
		assert.Equal(t, list[1].(map[string]interface{})["t"], "2020-01-01")

		// excessive nesting depth returns depth exceeded error
		var deep strings.Builder
		for i := 0; i < maxAliasDepth+5; i++ {
			deep.WriteString(strings.Repeat(" ", i*2))
			deep.WriteString("a:\n")
		}
		deep.WriteString(strings.Repeat(" ", (maxAliasDepth+5)*2))
		deep.WriteString("v: 1\n")
		_, err = Read([]byte(deep.String()))
		assert.Error(t, err, "nesting depth exceeded")

		// nested map with non-string keys prunes nil entries
		r, err = Read([]byte("m:\n  1: one\n  2: null\n  3:\n    4: four\n    5: null\n"))
		assert.Nil(t, err)
		// yaml.v3 decodes non-string mapping keys as map[interface{}]interface{} or map[string]interface{}
		assert.NotNil(t, r["m"])
		// Also test pruneValue directly for map[interface{}]interface{}
		rawMap := map[interface{}]interface{}{1: "one", 2: nil, 3: map[interface{}]interface{}{"x": nil, "y": "ok"}}
		pruneValue(rawMap)
		assert.Equal(t, len(rawMap), 2)
		assert.Equal(t, rawMap[1], "one")
		nested := rawMap[3].(map[interface{}]interface{})
		assert.Equal(t, len(nested), 1)
		assert.Equal(t, nested["y"], "ok")
	})
}
