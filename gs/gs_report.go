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
	"io"
	"os"
	"sort"
	"strings"

	"go-spring.dev/spring/gs/cond"
)

type condReportEntry struct {
	id       string
	bean     string
	fileLine string
	detail   string
}

type condReport struct {
	profiles []string
	positive []condReportEntry
	negative []condReportEntry
}

func newCondReport(profiles []string) *condReport {
	return &condReport{profiles: profiles}
}

func (r *condReport) recordMatch(b *BeanDefinition) {
	if b.cond == nil {
		return
	}
	r.positive = append(r.positive, condReportEntry{
		id:       b.ID(),
		bean:     b.displayName(),
		fileLine: b.FileLine(),
		detail:   formatCond(b.cond),
	})
}

func (r *condReport) recordFilter(b *BeanDefinition, reason string) {
	r.negative = append(r.negative, condReportEntry{
		id:       b.ID(),
		bean:     b.displayName(),
		fileLine: b.FileLine(),
		detail:   reason,
	})
}

func (r *condReport) String() string {
	sort.Slice(r.positive, func(i, j int) bool { return r.positive[i].id < r.positive[j].id })
	sort.Slice(r.negative, func(i, j int) bool { return r.negative[i].id < r.negative[j].id })

	var sb strings.Builder
	sb.WriteString("================ CONDITIONS EVALUATION REPORT ================\n")
	if len(r.profiles) > 0 {
		fmt.Fprintf(&sb, "Active profiles: %s\n", strings.Join(r.profiles, ", "))
	} else {
		sb.WriteString("Active profiles: (none)\n")
	}

	sb.WriteString("Positive matches:\n")
	if len(r.positive) == 0 {
		sb.WriteString("  (none)\n")
	} else {
		for _, e := range r.positive {
			fmt.Fprintf(&sb, "  %s\n", e.bean)
			if e.fileLine != "" && e.fileLine != ":0" {
				fmt.Fprintf(&sb, "    %s\n", e.fileLine)
			}
			fmt.Fprintf(&sb, "    matched: %s\n", e.detail)
		}
	}

	sb.WriteString("Negative matches:\n")
	if len(r.negative) == 0 {
		sb.WriteString("  (none)\n")
	} else {
		for _, e := range r.negative {
			fmt.Fprintf(&sb, "  %s\n", e.bean)
			if e.fileLine != "" && e.fileLine != ":0" {
				fmt.Fprintf(&sb, "    %s\n", e.fileLine)
			}
			fmt.Fprintf(&sb, "    filtered: %s\n", e.detail)
		}
	}

	sb.WriteString("==============================================================\n")
	return sb.String()
}

func (r *condReport) writeTo(w io.Writer) {
	if w == nil {
		w = os.Stdout
	}
	_, _ = io.WriteString(w, r.String())
}

func formatCond(c cond.Condition) string {
	if s, ok := c.(fmt.Stringer); ok {
		return s.String()
	}
	return fmt.Sprintf("%T", c)
}

func (c *container) activeProfiles() []string {
	if !c.properties.Has("spring.config.profiles") {
		return nil
	}
	if val := strings.TrimSpace(c.properties.Get("spring.config.profiles")); val != "" {
		var profiles []string
		for _, p := range strings.Split(val, ",") {
			if p = strings.TrimSpace(p); p != "" {
				profiles = append(profiles, p)
			}
		}
		return profiles
	}
	var profiles []string
	for i := 0; ; i++ {
		k := fmt.Sprintf("spring.config.profiles[%d]", i)
		if !c.properties.Has(k) {
			break
		}
		if p := strings.TrimSpace(c.properties.Get(k)); p != "" {
			profiles = append(profiles, p)
		}
	}
	return profiles
}
