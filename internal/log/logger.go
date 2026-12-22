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

package log

import (
	"log/slog"
	"os"
	"sync"

	"go-spring.dev/spring/internal/utils"
)

type Logger = slog.Logger

type namedLogger struct {
	name   string
	logger *Logger
}

// Registry stores named loggers isolated to a single scope (global or per-App).
type Registry struct {
	mu      sync.RWMutex
	loggers map[string]*namedLogger
	primary *namedLogger
}

// NewRegistry creates an empty logger Registry.
func NewRegistry() *Registry {
	return &Registry{
		loggers: make(map[string]*namedLogger),
	}
}

// SetLogger registers a named logger into this registry.
// A nil logger is ignored to prevent runtime nil dereferences.
func (r *Registry) SetLogger(loggerName string, logger *Logger, primary ...bool) {
	if logger == nil {
		return
	}
	named := &namedLogger{name: loggerName, logger: logger}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.loggers == nil {
		r.loggers = make(map[string]*namedLogger)
	}
	r.loggers[loggerName] = named
	if (len(primary) > 0 && primary[0]) || loggerName == "" || (r.primary != nil && r.primary.name == loggerName) {
		r.primary = named
	}
}

// GetLogger returns a named logger from this registry, or nil if absent.
func (r *Registry) GetLogger(loggerName string) *Logger {
	r.mu.RLock()
	var named *namedLogger
	if loggerName == "" {
		named = r.primary
	} else {
		named = r.loggers[loggerName]
	}
	r.mu.RUnlock()
	if named == nil {
		return nil
	}
	if named.name == "" {
		return named.logger
	}
	return named.logger.With("logger", named.name)
}

// Delete removes a named logger from this registry. If it was also registered
// as the primary logger (""), the primary alias is cleared as well.
func (r *Registry) Delete(loggerName string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.loggers, loggerName)
	if loggerName == "" || (r.primary != nil && r.primary.name == loggerName) {
		r.primary = nil
	}
}

var defaultRegistry = NewRegistry()

func init() {
	slogOptions := &slog.HandlerOptions{
		AddSource: true,
		Level:     slog.LevelInfo,
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && slog.SourceKey == attr.Key {
				if source, ok := attr.Value.Any().(*slog.Source); ok && source != nil {
					source.File = utils.StripTypeName(source.File)
				}
			}
			return attr
		},
	}
	SetLogger("go-spring", slog.New(slog.NewTextHandler(os.Stdout, slogOptions)), true)
}

func SetLogger(loggerName string, logger *Logger, primary ...bool) {
	defaultRegistry.SetLogger(loggerName, logger, primary...)
}

func GetLogger(loggerName string) *Logger {
	return defaultRegistry.GetLogger(loggerName)
}
