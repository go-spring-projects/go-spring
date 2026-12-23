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
	"log/slog"

	"go-spring.dev/spring/internal/log"
)

type Logger = slog.Logger

func SetLogger(loggerName string, logger *Logger, primary ...bool) {
	log.SetLogger(loggerName, logger, primary...)
}

func GetLogger(getOptions ...GetLogOption) *Logger {
	options := &logOptions{}
	for _, fn := range getOptions {
		if fn != nil {
			fn(options)
		}
	}
	return log.GetLogger(options.loggerName)
}

type GetLogOption func(*logOptions)

type logOptions struct {
	loggerName string
}

func WithLogName(name string) GetLogOption {
	return func(options *logOptions) {
		options.loggerName = name
	}
}
