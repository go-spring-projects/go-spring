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
	"time"

	"github.com/spf13/cast"
)

// Flatten can expand the nested array, slice and map.
func Flatten(m map[string]any) map[string]string {
	result := make(map[string]string)
	for key, val := range m {
		flatten(key, val, result)
	}
	return result
}

type flatEntry struct {
	val    string
	isNull bool
}

func flattenMapEntries(m map[string]any) map[string]flatEntry {
	result := make(map[string]flatEntry)
	for key, val := range m {
		flattenEntry(key, val, result)
	}
	return result
}

func flattenEntry(key string, val any, result map[string]flatEntry) {
	if val == nil {
		result[key] = flatEntry{isNull: true}
		return
	}
	switch v := reflect.ValueOf(val); v.Kind() {
	case reflect.Map:
		if v.Len() == 0 {
			result[key] = flatEntry{isNull: true}
			return
		}
		for _, k := range v.MapKeys() {
			mapKey := cast.ToString(k.Interface())
			mapValue := v.MapIndex(k).Interface()
			flattenEntry(key+"."+mapKey, mapValue, result)
		}
	case reflect.Array, reflect.Slice:
		if v.Len() == 0 {
			result[key] = flatEntry{isNull: true}
			return
		}
		for i := 0; i < v.Len(); i++ {
			subKey := fmt.Sprintf("%s[%d]", key, i)
			subValue := v.Index(i).Interface()
			flattenEntry(subKey, subValue, result)
		}
	default:
		if t, ok := val.(time.Time); ok {
			result[key] = flatEntry{val: t.Format(time.RFC3339Nano)}
			return
		}
		result[key] = flatEntry{val: cast.ToString(val)}
	}
}

// flatten can expand the nested array, slice and map.
func flatten(key string, val any, result map[string]string) {
	switch v := reflect.ValueOf(val); v.Kind() {
	case reflect.Map:
		if v.Len() == 0 {
			result[key] = ""
			return
		}
		for _, k := range v.MapKeys() {
			mapKey := cast.ToString(k.Interface())
			mapValue := v.MapIndex(k).Interface()
			flatten(key+"."+mapKey, mapValue, result)
		}
	case reflect.Array, reflect.Slice:
		if v.Len() == 0 {
			result[key] = ""
			return
		}
		for i := 0; i < v.Len(); i++ {
			subKey := fmt.Sprintf("%s[%d]", key, i)
			subValue := v.Index(i).Interface()
			flatten(subKey, subValue, result)
		}
	default:
		if t, ok := val.(time.Time); ok {
			result[key] = t.Format(time.RFC3339Nano)
			return
		}
		result[key] = cast.ToString(val)
	}
}
