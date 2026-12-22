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
	"sync/atomic"

	"go-spring.dev/spring/conf"
)

var _ conf.Value = (*Uint64)(nil)

// An Uint64 is an atomic uint64 value that can be dynamic refreshed.
type Uint64 struct {
	v atomic.Uint64
}

// Store atomically stores val.
func (x *Uint64) Store(v uint64) {
	x.v.Store(v)
}

// Value returns the stored uint64 value.
func (x *Uint64) Value() uint64 {
	return x.v.Load()
}

func (x *Uint64) prepare(p *conf.Properties, param conf.BindParam) (func(), error) {
	var u uint64
	if err := p.Bind(&u, conf.Param(param)); err != nil {
		return nil, err
	}
	return func() { x.v.Store(u) }, nil
}

// OnRefresh refreshes the stored value.
func (x *Uint64) OnRefresh(p *conf.Properties, param conf.BindParam) error {
	commit, err := x.prepare(p, param)
	if err != nil {
		return err
	}
	commit()
	return nil
}

// MarshalJSON returns the JSON encoding of x.
func (x *Uint64) MarshalJSON() ([]byte, error) {
	return json.Marshal(x.Value())
}
