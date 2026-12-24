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

package gs

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"

	"go-spring.dev/spring/conf"
)

type AppConfiguration struct {
	resourceLocator  ResourceLocator
	envSource        func() []string
	argsSource       func() []string
	ActiveProfiles   []string `value:"${spring.config.profiles:=}"`
	ConfigExtensions []string `value:"${spring.config.extensions:=.properties,.yaml,.yml,.toml,.tml}"`
}

func NewAppConfiguration(resourceLocator ResourceLocator) *AppConfiguration {
	return &AppConfiguration{
		resourceLocator: resourceLocator,
		envSource:       os.Environ,
		argsSource:      func() []string { return os.Args },
	}
}

// Load merges configuration in 5-layer priority order (low -> high):
//  1. application.{ext}
//  2. application-{profile}.{ext}
//  3. pre-set properties in props (e.g. app.Property)
//  4. GS_* environment variables
//  5. -D command-line arguments
//
// Bootstrap keys (spring.config.profiles, spring.config.extensions, spring.config.locations)
// are resolved from layers 3-5 so app.Property works without mutating global env vars.
func (e *AppConfiguration) Load(props *conf.Properties) error {
	if props == nil {
		return errors.New("props cannot be nil")
	}
	merged, err := e.LoadProps(props)
	if err != nil {
		return err
	}
	return copyProps(props, merged)
}

func copyProps(dst, src *conf.Properties) error {
	for _, k := range src.Keys() {
		if val, ok := src.Lookup(k); ok {
			if err := dst.Set(k, val); err != nil {
				return err
			}
		} else {
			if err := dst.Set(k, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// LoadProps loads and returns a freshly merged *conf.Properties applying the
// 5-layer priority order without mutating initProps.
func (e *AppConfiguration) LoadProps(initProps *conf.Properties) (*conf.Properties, error) {
	overrides := conf.New()
	if initProps != nil {
		if err := copyProps(overrides, initProps); err != nil {
			return nil, err
		}
	}

	if e.envSource != nil {
		if err := loadEnv(e.envSource(), overrides); err != nil {
			return nil, err
		}
	}
	if e.argsSource != nil {
		if err := loadCmdArgs(e.argsSource(), overrides); err != nil {
			return nil, err
		}
	}

	if err := overrides.Bind(e); err != nil {
		return nil, err
	}
	if rv := reflect.ValueOf(e.resourceLocator); rv.IsValid() && rv.Kind() == reflect.Ptr && !rv.IsNil() {
		if err := overrides.Bind(e.resourceLocator); err != nil {
			return nil, err
		}
	}

	// Layers 1-2: config files (base + active profiles).
	merged := conf.New()
	if err := e.loadProperties(merged); err != nil {
		return nil, err
	}

	// Layers 3-5: app.Property < env < cmd args override config files.
	if err := copyProps(merged, overrides); err != nil {
		return nil, err
	}
	return merged, nil
}

func (e *AppConfiguration) loadProperties(props *conf.Properties) error {
	var resources []Resource
	defer func() {
		for _, resource := range resources {
			_ = resource.Close()
		}
	}()

	for _, ext := range e.ConfigExtensions {
		sources, err := e.loadResource("application" + ext)
		if err != nil {
			return err
		}
		resources = append(resources, sources...)
	}

	for _, profile := range e.ActiveProfiles {
		for _, ext := range e.ConfigExtensions {
			sources, err := e.loadResource("application-" + profile + ext)
			if err != nil {
				return err
			}
			resources = append(resources, sources...)
		}
	}

	for _, resource := range resources {
		b, err := io.ReadAll(resource)
		if err != nil {
			return err
		}
		p, err := conf.Bytes(b, filepath.Ext(resource.Name()))
		if err != nil {
			return err
		}
		if err := copyProps(props, p); err != nil {
			return err
		}
	}

	return nil
}

func (e *AppConfiguration) loadResource(filename string) ([]Resource, error) {
	return e.resourceLocator.Locate(filename)
}
