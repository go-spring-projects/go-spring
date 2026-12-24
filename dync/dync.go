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

// Package dync provide dynamic property supported.
package dync

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"go-spring.dev/spring/conf"
	"go-spring.dev/spring/internal/utils"
)

// preparable is implemented by built-in dynamic value types to support
// two-phase atomic refresh (validate/bind all before committing any).
type preparable interface {
	prepare(p *conf.Properties, param conf.BindParam) (func(), error)
}

// A Field represents a refreshable struct field.
type Field struct {
	value             conf.Value
	param             conf.BindParam
	hasPlaceholderTag bool
}

// Properties refreshes registered fields dynamically and concurrently.
// Note: custom conf.Value.OnRefresh implementations must not re-enter
// Properties.Set, Remove, Refresh, or BindValue on the same Properties instance.
type Properties struct {
	mu     sync.Mutex
	value  atomic.Value
	fields []*Field
}

// New returns a Properties.
func New() *Properties {
	p := &Properties{}
	p.value.Store(conf.New())
	return p
}

func (p *Properties) load() *conf.Properties {
	return p.value.Load().(*conf.Properties)
}

// Keys returns all sorted keys.
func (p *Properties) Keys() []string {
	return p.load().Keys()
}

// Has returns whether key exists.
func (p *Properties) Has(key string) bool {
	return p.load().Has(key)
}

// Lookup returns key's value and whether it exists.
func (p *Properties) Lookup(key string) (string, bool) {
	return p.load().Lookup(key)
}

// Get returns key's value.
func (p *Properties) Get(key string, opts ...conf.GetOption) string {
	return p.load().Get(key, opts...)
}

// Resolve resolves string value.
func (p *Properties) Resolve(s string) (string, error) {
	return p.load().Resolve(s)
}

// Bind binds properties to a value.
func (p *Properties) Bind(i any, args ...conf.BindArg) error {
	return p.load().Bind(i, args...)
}

// Set refresh properties value by key.
func (p *Properties) Set(key, value string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	old := p.load()
	prop := old.Copy()
	if err := prop.Set(key, value); nil != err {
		return err
	}
	return p.commitRefresh(old, prop, []string{key})
}

// Remove delete key from properties.
func (p *Properties) Remove(key string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	old := p.load()
	coped := conf.New()
	removed := []string{key}
	for _, k := range old.Keys() {
		if k == key || strings.HasPrefix(k, key+".") || strings.HasPrefix(k, key+"[") {
			if k != key {
				removed = append(removed, k)
			}
			continue
		}
		if val, ok := old.Lookup(k); ok {
			if err := coped.Set(k, val); nil != err {
				return err
			}
		} else if err := coped.Set(k, nil); nil != err {
			return err
		}
	}

	return p.commitRefresh(old, coped, removed)
}

// Refresh refreshes new Properties atomically.
func (p *Properties) Refresh(prop *conf.Properties) (err error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if prop == nil {
		prop = conf.New()
	} else {
		prop = prop.Copy()
	}

	old := p.load()
	if len(p.fields) == 0 {
		p.value.Store(prop)
		return nil
	}

	oldKeys := old.Keys()
	newKeys := prop.Keys()

	changes := make(map[string]struct{})
	{
		// property value has changed or added.
		for _, k := range newKeys {
			oldVal, oldOK := old.Lookup(k)
			newVal, newOK := prop.Lookup(k)
			if oldOK != newOK || oldVal != newVal || !old.Has(k) {
				changes[k] = struct{}{}
			}
		}
		// property key has deleted.
		for _, k := range oldKeys {
			if !prop.Has(k) {
				changes[k] = struct{}{}
			}
		}
	}

	if len(changes) == 0 {
		p.value.Store(prop)
		return nil
	}

	keys := utils.SortedKeysMap(changes)
	return p.commitRefresh(old, prop, keys)
}

func keyMatchesPrefix(key, prefix string) bool {
	if prefix == "" {
		return true
	}
	s := strings.TrimPrefix(key, prefix)
	if len(s) == len(key) {
		return false
	}
	return len(s) == 0 || s[0] == '.' || s[0] == '['
}

func collectPlaceholderKeys(old, prop *conf.Properties) []string {
	var keys []string
	seen := make(map[string]struct{})
	for _, props := range []*conf.Properties{old, prop} {
		for _, k := range props.Keys() {
			if _, ok := seen[k]; ok {
				continue
			}
			if strings.Contains(props.Get(k), "${") {
				seen[k] = struct{}{}
				keys = append(keys, k)
			}
		}
	}
	return keys
}

func fieldMatchesAnyKey(prefix string, keys []string) bool {
	for _, k := range keys {
		if keyMatchesPrefix(k, prefix) {
			return true
		}
	}
	return false
}

func valueTypeHasPlaceholderTag(v conf.Value) bool {
	t := reflect.TypeOf(v)
	if t == nil {
		return false
	}
	m, ok := t.MethodByName("Value")
	if !ok || m.Type.NumOut() != 1 {
		return false
	}
	return typeHasPlaceholderTag(m.Type.Out(0), make(map[reflect.Type]bool))
}

func typeHasPlaceholderTag(t reflect.Type, visited map[reflect.Type]bool) bool {
	for t.Kind() == reflect.Ptr || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	if visited[t] {
		return false
	}
	visited[t] = true
	for i := 0; i < t.NumField(); i++ {
		ft := t.Field(i)
		if tag, ok := ft.Tag.Lookup("value"); ok && tag != "-" {
			if parsed, err := conf.ParseTag(tag); err == nil && strings.Contains(parsed.Def, "${") {
				return true
			}
		}
		if typeHasPlaceholderTag(ft.Type, visited) {
			return true
		}
	}
	return false
}

func (p *Properties) commitRefresh(old, prop *conf.Properties, keys []string) error {
	if len(p.fields) == 0 {
		p.value.Store(prop)
		return nil
	}

	var placeholderKeys []string
	if len(keys) > 0 {
		placeholderKeys = collectPlaceholderKeys(old, prop)
	}

	updateIndexes := make(map[int]*Field)
	for index, field := range p.fields {
		if len(keys) > 0 && (field.param.Key == "" || field.hasPlaceholderTag || fieldMatchesAnyKey(field.param.Key, placeholderKeys)) {
			updateIndexes[index] = field
			continue
		}
		for _, key := range keys {
			if keyMatchesPrefix(key, field.param.Key) {
				updateIndexes[index] = field
				break
			}
		}
	}

	if len(updateIndexes) == 0 {
		p.value.Store(prop)
		return nil
	}

	updateFields := make([]*Field, 0, len(updateIndexes))
	{
		ints := make([]int, 0, len(updateIndexes))
		for k := range updateIndexes {
			ints = append(ints, k)
		}
		sort.Ints(ints)
		for _, k := range ints {
			updateFields = append(updateFields, updateIndexes[k])
		}
	}

	return p.refreshFields(old, prop, updateFields)
}

func (p *Properties) refreshFields(old, prop *conf.Properties, fields []*Field) error {
	type preparedItem struct {
		field  *Field
		commit func()
	}

	prepared := make([]preparedItem, 0, len(fields))
	var custom []*Field

	// Phase 1: prepare all built-in fields without mutating any state.
	for _, f := range fields {
		if pv, ok := f.value.(preparable); ok {
			commit, err := pv.prepare(prop, f.param)
			if err != nil {
				return err
			}
			prepared = append(prepared, preparedItem{field: f, commit: commit})
		} else {
			custom = append(custom, f)
		}
	}

	// Phase 2: refresh any custom conf.Value fields; rollback in reverse order on failure.
	var updatedCustom []*Field
	for _, f := range custom {
		if err := f.value.OnRefresh(prop, f.param); err != nil {
			errs := []error{err}
			for i := len(updatedCustom) - 1; i >= 0; i-- {
				u := updatedCustom[i]
				if rbErr := u.value.OnRefresh(old, u.param); rbErr != nil {
					errs = append(errs, rbErr)
				}
			}
			return errors.Join(errs...)
		}
		updatedCustom = append(updatedCustom, f)
	}

	// Phase 3: commit properties snapshot and all prepared fields atomically.
	p.value.Store(prop)
	for _, item := range prepared {
		item.commit()
	}
	return nil
}

// BindValue binds properties to a value using a single consistent snapshot.
func (p *Properties) BindValue(v reflect.Value, param conf.BindParam) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	origLen := len(p.fields)
	snap := p.load()
	filter := func(i any, subParam conf.BindParam) (bool, error) {
		return p.bindValueLocked(snap, i, subParam)
	}
	if v.Kind() == reflect.Ptr {
		ok, err := filter(v.Interface(), param)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
	}
	if err := conf.BindValue(snap, v.Elem(), v.Elem().Type(), param, filter); err != nil {
		clear(p.fields[origLen:])
		p.fields = p.fields[:origLen]
		return err
	}
	return nil
}

func (p *Properties) bindValueLocked(snap *conf.Properties, i any, param conf.BindParam) (bool, error) {

	v, ok := i.(conf.Value)
	if !ok {
		return false, nil
	}

	err := v.OnRefresh(snap, param)
	if err != nil {
		return false, err
	}

	p.fields = append(p.fields, &Field{
		value:             v,
		param:             param,
		hasPlaceholderTag: strings.Contains(param.Tag.Def, "${") || valueTypeHasPlaceholderTag(v),
	})
	return true, nil
}
