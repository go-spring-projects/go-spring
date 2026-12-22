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
	"fmt"
	"reflect"
	"strings"

	"go-spring.dev/spring/gs/arg"
)

// WiringFrame represents one bean frame in a dependency wiring chain.
type WiringFrame struct {
	Bean  *BeanDefinition
	Stage string
	Field string
	Step  string
}

func (f WiringFrame) beanWithField() string {
	if f.Bean == nil {
		return f.Field
	}
	name := f.Bean.displayName()
	if f.Field == "" {
		return name
	}
	// If name is "pkg/path.Type (name=BeanName)", insert ".Field" after "pkg/path.Type".
	if idx := strings.Index(name, " (name="); idx > 0 {
		return name[:idx] + "." + f.Field + name[idx:]
	}
	return name + "." + f.Field
}

func (f WiringFrame) frameLabel() string {
	if f.Field != "" {
		return f.beanWithField()
	}
	if f.Stage == "depends-on" && f.Step != "" {
		return fmt.Sprintf("%s (%s)", f.Bean.displayName(), f.Step)
	}
	return f.Bean.displayName()
}

// WiringError is a structured error returned when container refresh, Get, or Wire fails.
// It formats failures like a native Go stack trace: "<op>: <cause>" on the first line,
// followed by bean frames ordered root-cause-first with tab-indented file:line locations.
type WiringError struct {
	Op     string
	Frames []WiringFrame // ordered caller -> root cause (stack push order)
	Cause  error
}

func newWiringError(op string, stack *wiringStack, cause error) error {
	var frames []WiringFrame
	if stack != nil && len(stack.frames) > 0 {
		frames = make([]WiringFrame, len(stack.frames))
		copy(frames, stack.frames)
	}
	return &WiringError{
		Op:     op,
		Frames: frames,
		Cause:  cause,
	}
}

func (e *WiringError) Unwrap() error {
	return e.Cause
}

func (e *WiringError) Error() string {
	var sb strings.Builder
	sb.WriteString(e.Op)
	if e.Cause != nil {
		sb.WriteString(": ")
		sb.WriteString(e.Cause.Error())
	}

	// Print bean stack frames root-cause-first (like Go panic stack trace).
	for i := len(e.Frames) - 1; i >= 0; i-- {
		f := e.Frames[i]
		sb.WriteByte('\n')
		sb.WriteString(f.frameLabel())
		if f.Bean != nil && f.Bean.file != "" {
			sb.WriteString("\n\t")
			sb.WriteString(f.Bean.FileLine())
		}
	}

	return sb.String()
}

func trimRootTypePrefix(fieldPath string) string {
	if idx := strings.IndexByte(fieldPath, '.'); idx >= 0 && idx < len(fieldPath)-1 {
		return fieldPath[idx+1:]
	}
	return fieldPath
}

// extractArgStep unwraps leading *arg.ArgError layers belonging to a single
// Callable invocation into a concise step label (e.g. "arg #3 -> option arg #0: T")
// and returns the clean underlying cause.
func extractArgStep(err error) (string, error) {
	var parts []string
	var leafParam reflect.Type
	curr := err
	for {
		argErr, ok := curr.(*arg.ArgError)
		if !ok {
			break
		}
		if argErr.IsOption {
			parts = append(parts, fmt.Sprintf("option arg #%d", argErr.Index))
		} else {
			parts = append(parts, fmt.Sprintf("arg #%d", argErr.Index))
		}
		leafParam = argErr.ParamType
		curr = argErr.Err
	}
	if len(parts) == 0 {
		return "", err
	}
	step := strings.Join(parts, " -> ")
	if leafParam != nil {
		step += ": " + leafParam.String()
	}
	return step, curr
}
