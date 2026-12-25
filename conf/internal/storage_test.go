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

package internal

import (
	"testing"

	"go-spring.dev/spring/internal/utils/assert"
)

func TestStorage(t *testing.T) {

	t.Run("invalid keys", func(t *testing.T) {
		s := NewStorage()
		assert.Nil(t, s.Data())
		assert.Nil(t, s.Keys())

		subKeys, err := s.SubKeys("m", false)
		assert.Nil(t, err)
		assert.Nil(t, subKeys)

		assert.False(t, s.Has("m[b]"))

		subKeys, err = s.SubKeys("m[b]", false)
		assert.Error(t, err, "invalid key 'm\\[b]'")

		err = s.Set("m[b]", "123")
		assert.Error(t, err, "invalid key 'm\\[b]'")

		err = s.Set("[0].x", "123")
		assert.Error(t, err, "invalid key '\\[0].x'")
	})

	t.Run("storage keys", func(t *testing.T) {
		s := NewStorage()

		err := s.Set("a.b[0].c", "")
		assert.Nil(t, err)
		assert.Equal(t, s.Keys(), []string{"a.b[0].c"})

		err = s.Set("a.b[0].c[0]", "123")
		assert.Nil(t, err)
		assert.Equal(t, s.Keys(), []string{"a.b[0].c[0]"})

		err = s.Set("a.b[0].d", "")
		assert.Nil(t, err)
		assert.Equal(t, s.Keys(), []string{"a.b[0].c[0]", "a.b[0].d"})

		err = s.Set("a.b[0].d.e", "123")
		assert.Nil(t, err)
		assert.Equal(t, s.Keys(), []string{"a.b[0].c[0]", "a.b[0].d.e"})
	})

	t.Run("simple k-v data", func(t *testing.T) {
		s := NewStorage()
		assert.False(t, s.Has("a"))

		err := s.Set("a", "b")
		assert.Nil(t, err)
		assert.True(t, s.Has("a"))
		assert.Equal(t, s.Get("a"), "b")

		err = s.Set("a[0]", "x")
		assert.Error(t, err, "property 'a' is a value but 'a\\[0]' wants other type")
		err = s.Set("a.y", "x")
		assert.Error(t, err, "property 'a' is a value but 'a\\.y' wants other type")
		assert.Equal(t, s.Keys(), []string{"a"})

		_, err = s.SubKeys("a", false)
		assert.Error(t, err, "property 'a' is value")

		err = s.Set("a", "c")
		assert.Nil(t, err)
		assert.True(t, s.Has("a"))
		assert.Equal(t, s.Get("a"), "c")

		err = s.Set("a[0]", "x")
		assert.Error(t, err, "property 'a' is a value but 'a\\[0]' wants other type")
		err = s.Set("a.y", "x")
		assert.Error(t, err, "property 'a' is a value but 'a\\.y' wants other type")
		assert.Equal(t, s.Keys(), []string{"a"})

		err = s.Set("a", "c")
		assert.Nil(t, err)
		assert.True(t, s.Has("a"))
		assert.Equal(t, s.Get("a"), "c")

		err = s.Set("a[0]", "x")
		assert.Error(t, err, "property 'a' is a value but 'a\\[0]' wants other type")
		err = s.Set("a.y", "x")
		assert.Error(t, err, "property 'a' is a value but 'a\\.y' wants other type")
		assert.Equal(t, s.Keys(), []string{"a"})

		s1 := s.Copy()
		assert.Equal(t, s1.Keys(), []string{"a"})
	})

	t.Run("nested k-v data", func(t *testing.T) {
		s := NewStorage()
		assert.False(t, s.Has("m.x"))

		err := s.Set("m.x", "y")
		assert.Nil(t, err)
		assert.True(t, s.Has("m"))
		assert.True(t, s.Has("m.x"))
		assert.Equal(t, s.Get("m.x"), "y")

		err = s.Set("m", "w")
		assert.Error(t, err, "property 'm' is a map but 'm' wants other type")
		err = s.Set("m[0]", "f")
		assert.Error(t, err, "property 'm' is a map but 'm\\[0]' wants other type")
		assert.Equal(t, s.Keys(), []string{"m.x"})

		subKeys, err := s.SubKeys("m", false)
		assert.Nil(t, err)
		assert.Equal(t, subKeys, []string{"x"})

		err = s.Set("m.x", "z")
		assert.Nil(t, err)
		assert.True(t, s.Has("m"))
		assert.True(t, s.Has("m.x"))
		assert.False(t, s.Has("m[0]"))
		assert.Equal(t, s.Get("m.x"), "z")

		err = s.Set("m", "w")
		assert.Error(t, err, "property 'm' is a map but 'm' wants other type")
		err = s.Set("m[0]", "f")
		assert.Error(t, err, "property 'm' is a map but 'm\\[0]' wants other type")
		assert.Equal(t, s.Keys(), []string{"m.x"})

		subKeys, err = s.SubKeys("m", false)
		assert.Nil(t, err)
		assert.Equal(t, subKeys, []string{"x"})

		err = s.Set("m.t", "q")
		assert.Nil(t, err)
		assert.True(t, s.Has("m"))
		assert.True(t, s.Has("m.t"))
		assert.Equal(t, s.Get("m.x"), "z")
		assert.Equal(t, s.Get("m.t"), "q")

		err = s.Set("m", "w")
		assert.Error(t, err, "property 'm' is a map but 'm' wants other type")
		err = s.Set("m[0]", "f")
		assert.Error(t, err, "property 'm' is a map but 'm\\[0]' wants other type")
		err = s.Set("m.t[0]", "f")
		assert.Error(t, err, "property 'm.t' is a value but 'm.t\\[0]' wants other type")
		assert.Equal(t, s.Keys(), []string{"m.t", "m.x"})

		subKeys, err = s.SubKeys("m", false)
		assert.Nil(t, err)
		assert.Equal(t, subKeys, []string{"t", "x"})

		err = s.Set("m", "")
		assert.Nil(t, err)
		assert.Equal(t, s.Keys(), []string{"m.t", "m.x"})

		s1 := s.Copy()
		assert.Equal(t, s1.Keys(), []string{"m.t", "m.x"})
	})

	t.Run("array k-v data", func(t *testing.T) {
		s := NewStorage()
		assert.False(t, s.Has("s[0]"))

		err := s.Set("s[0]", "p")
		assert.Nil(t, err)
		assert.True(t, s.Has("s"))
		assert.True(t, s.Has("s[0]"))
		assert.Equal(t, s.Get("s[0]"), "p")

		err = s.Set("s", "w")
		assert.Error(t, err, "property 's' is an array but 's' wants other type")
		err = s.Set("s.x", "f")
		assert.Error(t, err, "property 's' is an array but 's\\.x' wants other type")
		assert.Equal(t, s.Keys(), []string{"s[0]"})

		subKeys, err := s.SubKeys("s", false)
		assert.Nil(t, err)
		assert.Equal(t, subKeys, []string{"0"})

		err = s.Set("s[0]", "q")
		assert.Nil(t, err)
		assert.True(t, s.Has("s"))
		assert.True(t, s.Has("s[0]"))
		assert.False(t, s.Has("s.0"))
		assert.Equal(t, s.Get("s[0]"), "q")

		err = s.Set("s", "w")
		assert.Error(t, err, "property 's' is an array but 's' wants other type")
		err = s.Set("s.x", "f")
		assert.Error(t, err, "property 's' is an array but 's\\.x' wants other type")
		assert.Equal(t, s.Keys(), []string{"s[0]"})

		subKeys, err = s.SubKeys("s", false)
		assert.Nil(t, err)
		assert.Equal(t, subKeys, []string{"0"})

		err = s.Set("s[1]", "o")
		assert.Nil(t, err)
		assert.True(t, s.Has("s"))
		assert.True(t, s.Has("s[1]"))
		assert.Equal(t, s.Get("s[0]"), "q")
		assert.Equal(t, s.Get("s[1]"), "o")

		err = s.Set("s", "w")
		assert.Error(t, err, "property 's' is an array but 's' wants other type")
		err = s.Set("s.x", "f")
		assert.Error(t, err, "property 's' is an array but 's\\.x' wants other type")
		assert.Equal(t, s.Keys(), []string{"s[0]", "s[1]"})

		subKeys, err = s.SubKeys("s", false)
		assert.Nil(t, err)
		assert.Equal(t, subKeys, []string{"0", "1"})

		err = s.Set("s", "")
		assert.Nil(t, err)
		assert.Equal(t, s.Keys(), []string{"s[0]", "s[1]"})

		s1 := s.Copy()
		assert.Equal(t, s1.Keys(), []string{"s[0]", "s[1]"})
	})

	t.Run("recursive subkeys and empty copy", func(t *testing.T) {
		empty := NewStorage()
		emptyCopy := empty.Copy()
		assert.Nil(t, emptyCopy.Data())
		assert.Nil(t, emptyCopy.Keys())

		s := NewStorage()
		assert.Nil(t, s.Set("m.a.b", "1"))
		assert.Nil(t, s.Set("m.c", "2"))
		assert.Nil(t, s.Set("m.d[0]", "3"))

		subKeys, err := s.SubKeys("m", true)
		assert.Nil(t, err)
		assert.Equal(t, subKeys, []string{"a.b", "c", "d.0"})

		val, ok := s.Lookup("m.c")
		assert.True(t, ok)
		assert.Equal(t, val, "2")
		_, ok = s.Lookup("m")
		assert.False(t, ok)
		_, ok = s.Lookup("missing")
		assert.False(t, ok)
	})

	t.Run("SetNull vs explicit empty string and promotion", func(t *testing.T) {
		s := NewStorage()
		assert.Nil(t, s.SetNull("section"))
		assert.True(t, s.Has("section"))
		assert.Equal(t, s.Keys(), []string{"section"})
		_, ok := s.Lookup("section")
		assert.False(t, ok)

		// Copy preserves null marker.
		cp := s.Copy()
		assert.True(t, cp.Has("section"))
		_, ok = cp.Lookup("section")
		assert.False(t, ok)

		// Explicit empty string upgrades null node and is visible in Lookup.
		assert.Nil(t, s.Set("section", ""))
		assert.True(t, s.Has("section"))
		val, ok := s.Lookup("section")
		assert.True(t, ok)
		assert.Equal(t, val, "")

		// Value overridden by SetNull resets to null node; value overridden by "" becomes explicit empty.
		assert.Nil(t, s.Set("port", "8080"))
		assert.Nil(t, s.SetNull("port"))
		assert.True(t, s.Has("port"))
		_, ok = s.Lookup("port")
		assert.False(t, ok)

		assert.Nil(t, s.Set("name", "abc"))
		assert.Nil(t, s.Set("name", ""))
		val, ok = s.Lookup("name")
		assert.True(t, ok)
		assert.Equal(t, val, "")

		// Promoting null node to map clears leaf entry and keeps subkey.
		assert.Nil(t, s.SetNull("mw.prometheus"))
		assert.Nil(t, s.Set("mw.prometheus.path", "/metrics"))
		assert.True(t, s.Has("mw.prometheus"))
		assert.Equal(t, s.Get("mw.prometheus.path"), "/metrics")
		// Subsequent SetNull on existing map keeps map intact.
		assert.Nil(t, s.SetNull("mw.prometheus"))
		assert.Equal(t, s.Get("mw.prometheus.path"), "/metrics")

		// Invalid key returns error.
		assert.Error(t, s.SetNull("[0].x"), "invalid key '\\[0].x'")
		assert.Nil(t, recursiveSubKeys(&treeNode{node: nodeTypeNil}))
	})

}
