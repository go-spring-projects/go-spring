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
	"fmt"
	"reflect"
	"sort"
	"sync"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
)

var (
	validatorsMu sync.RWMutex
	validators   = map[string]Validator{
		"expr": &exprValidator{},
	}
)

// Validator is interface for validating a field.
type Validator interface {
	Field(tag string, i any) error
}

// Register registers a Validator with tag name. Passing a nil Validator removes it.
func Register(name string, v Validator) {
	validatorsMu.Lock()
	defer validatorsMu.Unlock()
	if v == nil {
		delete(validators, name)
		return
	}
	validators[name] = v
}

type matchedValidator struct {
	name string
	tag  string
	v    Validator
}

// Validate validates a single variable.
func Validate(tag reflect.StructTag, i any) error {
	if len(tag) == 0 {
		return nil
	}
	validatorsMu.RLock()
	var matched []matchedValidator
	for name, v := range validators {
		if s, ok := tag.Lookup(name); ok && s != "-" {
			matched = append(matched, matchedValidator{name: name, tag: s, v: v})
		}
	}
	validatorsMu.RUnlock()

	if len(matched) > 1 {
		sort.Slice(matched, func(i, j int) bool {
			return matched[i].name < matched[j].name
		})
	}

	for _, m := range matched {
		if err := m.v.Field(m.tag, i); err != nil {
			return err
		}
	}
	return nil
}

type visitKey struct {
	ptr uintptr
	typ reflect.Type
}

// ValidateStruct validates a single struct.
func ValidateStruct(s any) error {
	if s == nil {
		return nil
	}
	sValue := reflect.ValueOf(s)
	var visited map[visitKey]struct{}
	if reflect.Ptr == sValue.Type().Kind() {
		// ignore validate nil value
		if sValue.IsNil() {
			return nil
		}
		visited = map[visitKey]struct{}{
			{ptr: sValue.Pointer(), typ: sValue.Type()}: {},
		}
		sValue = sValue.Elem()
	}
	return validStruct(sValue, visited)
}

func validStruct(v reflect.Value, visited map[visitKey]struct{}) error {
	vType := v.Type()
	if reflect.Struct != vType.Kind() {
		return fmt.Errorf("%s: is not a struct", vType.String())
	}

	for i := 0; i < v.NumField(); i++ {
		fieldVal := v.Field(i)
		fieldType := vType.Field(i)
		if !fieldType.IsExported() {
			continue
		}

		if err := Validate(fieldType.Tag, fieldVal.Interface()); nil != err {
			return err
		}

		if err := validValue(fieldVal, visited); err != nil {
			return err
		}
	}

	return nil
}

func isStructOrPtr(t reflect.Type) bool {
	return t.Kind() == reflect.Struct || (t.Kind() == reflect.Ptr && t.Elem().Kind() == reflect.Struct)
}

func validValue(v reflect.Value, visited map[visitKey]struct{}) error {
	switch v.Kind() {
	case reflect.Struct:
		return validStruct(v, visited)
	case reflect.Ptr:
		if !v.IsNil() && v.Elem().Kind() == reflect.Struct {
			key := visitKey{ptr: v.Pointer(), typ: v.Type()}
			if visited == nil {
				visited = make(map[visitKey]struct{})
			}
			if _, seen := visited[key]; seen {
				return nil
			}
			visited[key] = struct{}{}
			return validStruct(v.Elem(), visited)
		}
	case reflect.Slice, reflect.Array:
		if isStructOrPtr(v.Type().Elem()) {
			for i := 0; i < v.Len(); i++ {
				if err := validValue(v.Index(i), visited); err != nil {
					return err
				}
			}
		}
	case reflect.Map:
		if isStructOrPtr(v.Type().Elem()) {
			iter := v.MapRange()
			for iter.Next() {
				if err := validValue(iter.Value(), visited); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type exprValidator struct {
	cache sync.Map // map[string]*vm.Program
}

func (d *exprValidator) compile(tag string) (*vm.Program, error) {
	if cached, ok := d.cache.Load(tag); ok {
		return cached.(*vm.Program), nil
	}
	program, err := expr.Compile(tag)
	if err != nil {
		return nil, err
	}
	actual, _ := d.cache.LoadOrStore(tag, program)
	return actual.(*vm.Program), nil
}

// Field validates a single variable.
func (d *exprValidator) Field(tag string, i any) error {
	program, err := d.compile(tag)
	if err != nil {
		return fmt.Errorf("eval %q returns: %w", tag, err)
	}
	r, err := expr.Run(program, map[string]any{"$": i})
	if err != nil {
		return fmt.Errorf("eval %q returns: %w", tag, err)
	}
	b, ok := r.(bool)
	if !ok {
		return fmt.Errorf("eval %q doesn't return bool", tag)
	}

	if !b {
		return fmt.Errorf("validate failed on %q for value %v", tag, i)
	}
	return nil
}
