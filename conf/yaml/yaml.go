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
	"fmt"

	"gopkg.in/yaml.v3"
)

const maxAliasDepth = 100

// Read parses []byte in the yaml format into map.
func Read(b []byte) (map[string]interface{}, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return map[string]interface{}{}, nil
	}

	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && root.ShortTag() == "!!null" {
		return map[string]interface{}{}, nil
	}

	if err := rewriteTimestampNodes(root, make(map[*yaml.Node]bool), make(map[*yaml.Node]bool), 0); err != nil {
		return nil, err
	}

	m := make(map[string]interface{})
	if err := doc.Decode(&m); err != nil {
		return nil, err
	}
	pruneNilValues(m)
	return m, nil
}

// rewriteTimestampNodes marks YAML timestamp scalars as !!str so downstream
// conf converters receive the exact original date/time string, while letting
// yaml.v3 natively handle merge keys (<<), aliases, null docs, and types.
func rewriteTimestampNodes(n *yaml.Node, active, visited map[*yaml.Node]bool, depth int) error {
	if n == nil || visited[n] {
		return nil
	}
	if depth > maxAliasDepth {
		return fmt.Errorf("yaml: nesting depth exceeded")
	}
	if n.Kind == yaml.AliasNode {
		if active[n.Alias] {
			return fmt.Errorf("yaml: circular alias reference")
		}
		return rewriteTimestampNodes(n.Alias, active, visited, depth+1)
	}
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!timestamp" {
		n.Tag = "!!str"
		visited[n] = true
		return nil
	}
	active[n] = true
	for _, child := range n.Content {
		if err := rewriteTimestampNodes(child, active, visited, depth+1); err != nil {
			delete(active, n)
			return err
		}
	}
	delete(active, n)
	visited[n] = true
	return nil
}

// pruneNilValues removes nil entries (YAML null / empty scalar like `key:` or `key: null`)
// from maps while preserving explicit empty strings (`key: ""`) and empty maps/slices.
func pruneNilValues(m map[string]interface{}) {
	for k, v := range m {
		if v == nil {
			delete(m, k)
			continue
		}
		pruneValue(v)
	}
}

func pruneValue(v interface{}) {
	switch tv := v.(type) {
	case map[string]interface{}:
		pruneNilValues(tv)
	case map[interface{}]interface{}:
		for k, val := range tv {
			if val == nil {
				delete(tv, k)
				continue
			}
			pruneValue(val)
		}
	case []interface{}:
		for _, item := range tv {
			pruneValue(item)
		}
	}
}
