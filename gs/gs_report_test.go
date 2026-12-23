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
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"go-spring.dev/spring/gs/cond"
	"go-spring.dev/spring/internal/utils/assert"
)

type reportParent struct{}

func (p *reportParent) NewChild() *struct{ Child int } {
	return &struct{ Child int }{Child: 1}
}

type plainCond struct{}

func (plainCond) Matches(cond.Context) (bool, error) { return true, nil }

func TestConditionEvaluationReport(t *testing.T) {
	t.Run("disabled by default produces no output", func(t *testing.T) {
		c := New().(*container)
		var buf bytes.Buffer
		c.reportOut = &buf

		c.Object(&struct{ A int }{}).Name("filtered").On(cond.OnProfile("prod"))
		assert.Nil(t, c.Refresh())
		assert.Equal(t, buf.String(), "")
	})

	t.Run("enabled via GS_SPRING_DEBUG env prints positive and negative matches", func(t *testing.T) {
		var buf bytes.Buffer
		app := NewApp(
			WithoutBanner(),
			WithoutCmdArgs(),
			WithEnv([]string{
				"GS_SPRING_DEBUG=true",
				"GS_SPRING_CONFIG_PROFILES=dev,local",
				"GS_FEATURE_ON=true",
			}),
			WithResourceLocator(&memLocator{}),
		)
		app.container.reportOut = &buf

		app.Object(&struct{ A int }{}).Name("enabledBean").
			On(cond.OnProperty("feature.on", cond.HavingValue("true")))
		app.Object(&struct{ B int }{}).Name("prodOnlyBean").
			On(cond.OnProfile("prod"))
		app.Object(&struct{ C int }{}).Name("unconditionalBean")

		// Method bean whose parent is filtered out by condition.
		app.Object(&reportParent{}).Name("filteredParent").On(cond.OnProfile("prod"))
		app.Provide((*reportParent).NewChild)

		assert.Nil(t, app.Start(context.Background()))
		assert.Nil(t, app.Stop(context.Background()))

		out := buf.String()
		assert.True(t, strings.Contains(out, "CONDITIONS EVALUATION REPORT"))
		assert.True(t, strings.Contains(out, "Active profiles: dev, local"))
		assert.True(t, strings.Contains(out, "name=enabledBean"))
		assert.True(t, strings.Contains(out, `matched: OnProperty("feature.on", having="true")`))
		assert.True(t, strings.Contains(out, "name=prodOnlyBean"))
		assert.True(t, strings.Contains(out, `filtered: OnProfile("prod") did not match`))
		assert.True(t, strings.Contains(out, "filtered: parent bean missing"))
		assert.False(t, strings.Contains(out, "name=unconditionalBean"))
	})

	t.Run("empty matches, array profiles, and flush on resolve or wire error", func(t *testing.T) {
		// Array profiles and empty positive/negative sections.
		c1 := New().(*container)
		var buf1 bytes.Buffer
		c1.reportOut = &buf1
		assert.Nil(t, c1.Property("spring.debug", "true"))
		assert.Nil(t, c1.Property("spring.config.profiles[0]", "staging"))
		assert.Nil(t, c1.Property("spring.config.profiles[1]", "canary"))
		assert.Nil(t, c1.Refresh())

		out1 := buf1.String()
		assert.True(t, strings.Contains(out1, "Active profiles: staging, canary"))
		assert.True(t, strings.Contains(out1, "Positive matches:\n  (none)"))
		assert.True(t, strings.Contains(out1, "Negative matches:\n  (none)"))

		// No active profiles and custom non-Stringer condition, plus wire error still prints report.
		c2 := New().(*container)
		var buf2 bytes.Buffer
		c2.reportOut = &buf2
		assert.Nil(t, c2.Property("spring.debug", "true"))
		c2.Object(&struct{ X int }{}).Name("customMatched").On(plainCond{})
		c2.Object(&struct {
			Missing *struct{ M int } `autowire:""`
		}{}).Name("needsMissing")
		c2.Object(&struct{ M int }{}).Name("missingDep").On(cond.OnProperty("never.set"))

		err := c2.Refresh()
		assert.Error(t, err, "can't find bean")
		out2 := buf2.String()
		assert.True(t, strings.Contains(out2, "Active profiles: (none)"))
		assert.True(t, strings.Contains(out2, "matched: gs.plainCond"))
		assert.True(t, strings.Contains(out2, `filtered: OnProperty("never.set") did not match`))

		// Flush report when resolveBean fails on condition error.
		c3 := New().(*container)
		var buf3 bytes.Buffer
		c3.reportOut = &buf3
		assert.Nil(t, c3.Property("spring.debug", "true"))
		c3.Object(&struct{ A int }{}).Name("a").On(cond.OnMatches(func(cond.Context) (bool, error) {
			return false, errors.New("cond fail")
		}))
		assert.Error(t, c3.Refresh(), "cond fail")
		assert.True(t, strings.Contains(buf3.String(), "CONDITIONS EVALUATION REPORT"))

		// Default nil writer falls back to os.Stdout without panic.
		newCondReport(nil).writeTo(nil)
	})

	t.Run("filtered Configuration parent is evaluated once and Deleted bean is never resurrected", func(t *testing.T) {
		c := New().(*container)
		var buf bytes.Buffer
		c.reportOut = &buf
		assert.Nil(t, c.Property("spring.debug", "true"))

		var evalCount int
		c.Configuration(new(reportParent)).Name("parentCfg").On(cond.OnMatches(func(cond.Context) (bool, error) {
			evalCount++
			return false, nil
		}))

		// Cross-dependent conditions: A requires B missing, B requires A present.
		// Once B is resolved as Deleted while A is Resolving, B must stay Deleted.
		type beanA struct{ V int }
		type beanB struct{ V int }
		bdA := c.Object(&beanA{V: 1}).Name("crossA").On(cond.OnMissingBean("crossB"))
		bdB := c.Object(&beanB{V: 2}).Name("crossB").On(cond.OnBean("crossA"))

		assert.Nil(t, c.Refresh())
		assert.Equal(t, evalCount, 1)
		assert.Equal(t, bdA.status, Wired)
		assert.Equal(t, bdB.status, Deleted)

		out := buf.String()
		assert.Equal(t, strings.Count(out, "name=parentCfg"), 1)
		assert.Equal(t, strings.Count(out, "name=crossB"), 1)
		assert.True(t, strings.Contains(out, "name=crossA"))
	})
}
