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

// Package cond provides many conditions used when registering bean.
package cond

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
	"go-spring.dev/spring/conf"
	"go-spring.dev/spring/internal/utils"
)

var exprCache sync.Map // map[string]*vm.Program

func compileExpr(code string) (*vm.Program, error) {
	if cached, ok := exprCache.Load(code); ok {
		return cached.(*vm.Program), nil
	}
	program, err := expr.Compile(code)
	if err != nil {
		return nil, err
	}
	actual, _ := exprCache.LoadOrStore(code, program)
	return actual.(*vm.Program), nil
}

// UnimplementedMethod throws this error when calling an unimplemented method.
var UnimplementedMethod = errors.New("unimplemented method")

type BeanSelector = utils.BeanSelector
type BeanDefinition = utils.BeanDefinition

// Context defines some methods of IoC container that conditions use.
type Context interface {
	// Has returns whether the IoC container has a property.
	Has(key string) bool
	// Prop returns the property's value when the IoC container has it, or
	// returns empty string when the IoC container doesn't have it.
	Prop(key string, opts ...conf.GetOption) string
	// Find returns bean definitions that matched with the bean selector.
	Find(selector BeanSelector) ([]BeanDefinition, error)
}

// Condition is used when registering a bean to determine whether it's valid.
type Condition interface {
	Matches(ctx Context) (bool, error)
}

type FuncCond func(ctx Context) (bool, error)

func formatCondition(c Condition) string {
	if c == nil {
		return "<nil>"
	}
	if s, ok := c.(fmt.Stringer); ok {
		return s.String()
	}
	return fmt.Sprintf("%T", c)
}

func formatSelector(selector BeanSelector) string {
	switch s := selector.(type) {
	case string:
		return fmt.Sprintf("%q", s)
	case BeanDefinition:
		return s.ID()
	case reflect.Type:
		return s.String()
	default:
		if selector == nil {
			return "<nil>"
		}
		return utils.TypeName(selector)
	}
}

func (c FuncCond) Matches(ctx Context) (bool, error) {
	return c(ctx)
}

func (c FuncCond) String() string {
	return "OnMatches(func)"
}

// OK returns a Condition that always returns true.
func OK() Condition {
	return FuncCond(func(ctx Context) (bool, error) {
		return true, nil
	})
}

// not is a Condition that negating to another.
type not struct {
	c Condition
}

// Not returns a Condition that negating to another.
func Not(c Condition) Condition {
	return &not{c: c}
}

func (c *not) Matches(ctx Context) (bool, error) {
	ok, err := c.c.Matches(ctx)
	return !ok, err
}

func (c *not) String() string {
	return fmt.Sprintf("Not(%s)", formatCondition(c.c))
}

// onProperty is a Condition that checks a property and its value.
type onProperty struct {
	name           string
	havingValue    string
	matchIfMissing bool
}

func parseExprValue(val string) any {
	if strings.EqualFold(val, "true") {
		return true
	}
	if strings.EqualFold(val, "false") {
		return false
	}
	if i, err := strconv.ParseInt(val, 10, 64); err == nil {
		return i
	}
	if u, err := strconv.ParseUint(val, 10, 64); err == nil {
		return u
	}
	if f, err := strconv.ParseFloat(val, 64); err == nil {
		return f
	}
	return val
}

func (c *onProperty) Matches(ctx Context) (bool, error) {

	if !ctx.Has(c.name) {
		return c.matchIfMissing, nil
	}

	if c.havingValue == "" {
		return true, nil
	}

	val := ctx.Prop(c.name)
	if !strings.HasPrefix(c.havingValue, "go:") {
		return val == c.havingValue, nil
	}

	program, err := compileExpr(c.havingValue[3:])
	if err != nil {
		return false, err
	}
	r, err := expr.Run(program, map[string]any{"$": parseExprValue(val)})
	if nil != err {
		return false, err
	}

	b, ok := r.(bool)
	if !ok {
		return false, fmt.Errorf("eval %q doesn't return bool", c.havingValue[3:])
	}
	return b, nil
}

func (c *onProperty) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "OnProperty(%q", c.name)
	if c.havingValue != "" {
		fmt.Fprintf(&sb, ", having=%q", c.havingValue)
	}
	if c.matchIfMissing {
		sb.WriteString(", matchIfMissing=true")
	}
	sb.WriteByte(')')
	return sb.String()
}

// onMissingProperty is a Condition that returns true when a property doesn't exist.
type onMissingProperty struct {
	name string
}

func (c *onMissingProperty) Matches(ctx Context) (bool, error) {
	return !ctx.Has(c.name), nil
}

func (c *onMissingProperty) String() string {
	return fmt.Sprintf("OnMissingProperty(%q)", c.name)
}

// onBean is a Condition that returns true when finding more than one beans.
type onBean struct {
	selector BeanSelector
}

func (c *onBean) Matches(ctx Context) (bool, error) {
	beans, err := ctx.Find(c.selector)
	return len(beans) > 0, err
}

func (c *onBean) String() string {
	return fmt.Sprintf("OnBean(%s)", formatSelector(c.selector))
}

// onMissingBean is a Condition that returns true when finding no beans.
type onMissingBean struct {
	selector BeanSelector
}

func (c *onMissingBean) Matches(ctx Context) (bool, error) {
	beans, err := ctx.Find(c.selector)
	return len(beans) == 0, err
}

func (c *onMissingBean) String() string {
	return fmt.Sprintf("OnMissingBean(%s)", formatSelector(c.selector))
}

// onSingleBean is a Condition that returns true when finding only one bean.
type onSingleBean struct {
	selector BeanSelector
}

func (c *onSingleBean) Matches(ctx Context) (bool, error) {
	beans, err := ctx.Find(c.selector)
	return len(beans) == 1, err
}

func (c *onSingleBean) String() string {
	return fmt.Sprintf("OnSingleBean(%s)", formatSelector(c.selector))
}

// onExpression is a Condition that returns true when an expression returns true.
// Available helper functions inside the expression:
//   - has(key string) bool
//   - prop(key string, def ...string) string
//   - val(key string, def ...string) any (auto-parsed bool/int/uint/float/string)
//   - hasBean(selector string) bool
type onExpression struct {
	expression string
}

func (c *onExpression) Matches(ctx Context) (bool, error) {
	expression := strings.TrimSpace(c.expression)
	if expression == "" {
		return false, errors.New("empty expression")
	}

	var findErr error
	env := map[string]any{
		"has": func(key string) bool {
			return ctx.Has(key)
		},
		"prop": func(key string, def ...string) string {
			if !ctx.Has(key) {
				if len(def) > 0 {
					return def[0]
				}
				return ""
			}
			if len(def) > 0 {
				return ctx.Prop(key, conf.Def(def[0]))
			}
			return ctx.Prop(key)
		},
		"val": func(key string, def ...string) any {
			var raw string
			if !ctx.Has(key) {
				if len(def) > 0 {
					raw = def[0]
				}
			} else if len(def) > 0 {
				raw = ctx.Prop(key, conf.Def(def[0]))
			} else {
				raw = ctx.Prop(key)
			}
			return parseExprValue(raw)
		},
		"hasBean": func(selector string) bool {
			beans, err := ctx.Find(selector)
			if err != nil {
				findErr = err
				return false
			}
			return len(beans) > 0
		},
	}

	program, err := compileExpr(expression)
	if err != nil {
		return false, err
	}
	r, err := expr.Run(program, env)
	if findErr != nil {
		return false, findErr
	}
	if err != nil {
		return false, err
	}

	b, ok := r.(bool)
	if !ok {
		return false, fmt.Errorf("eval %q doesn't return bool", expression)
	}
	return b, nil
}

func (c *onExpression) String() string {
	return fmt.Sprintf("OnExpression(%q)", c.expression)
}

// onProfile is a Condition that returns true when any active profile in
// "spring.config.profiles" (comma-separated string or YAML/TOML array) matches profile.
type onProfile struct {
	profile string
}

func (c *onProfile) Matches(ctx Context) (bool, error) {
	target := strings.TrimSpace(c.profile)
	if target == "" {
		return false, nil
	}
	if !ctx.Has("spring.config.profiles") {
		return false, nil
	}
	val := ctx.Prop("spring.config.profiles")
	if val != "" {
		for _, p := range strings.Split(val, ",") {
			if p = strings.TrimSpace(p); p != "" && p == target {
				return true, nil
			}
		}
		return false, nil
	}
	for i := 0; ; i++ {
		k := fmt.Sprintf("spring.config.profiles[%d]", i)
		if !ctx.Has(k) {
			break
		}
		if p := strings.TrimSpace(ctx.Prop(k)); p != "" && p == target {
			return true, nil
		}
	}
	return false, nil
}

func (c *onProfile) String() string {
	return fmt.Sprintf("OnProfile(%q)", c.profile)
}

// Operator defines operation between conditions, including Or、And、None.
type Operator int

const (
	Or   = Operator(1) // at least one of the conditions must be met.
	And  = Operator(2) // all conditions must be met.
	None = Operator(3) // all conditions must be not met.
)

func (op Operator) String() string {
	switch op {
	case Or:
		return "OR"
	case And:
		return "AND"
	case None:
		return "NONE"
	default:
		return fmt.Sprintf("OP(%d)", op)
	}
}

// group is a Condition implemented by operation of Condition(s).
type group struct {
	op   Operator
	cond []Condition
}

// Group returns a Condition implemented by operation of Condition(s).
func Group(op Operator, cond ...Condition) Condition {
	return &group{op: op, cond: cond}
}

func (g *group) Matches(ctx Context) (bool, error) {

	if len(g.cond) == 0 {
		return false, errors.New("no condition in group")
	}

	switch g.op {
	case Or:
		for _, c := range g.cond {
			if ok, err := c.Matches(ctx); err != nil {
				return false, err
			} else if ok {
				return true, nil
			}
		}
		return false, nil
	case And:
		for _, c := range g.cond {
			if ok, err := c.Matches(ctx); err != nil {
				return false, err
			} else if !ok {
				return false, nil
			}
		}
		return true, nil
	case None:
		for _, c := range g.cond {
			if ok, err := c.Matches(ctx); err != nil {
				return false, err
			} else if ok {
				return false, nil
			}
		}
		return true, nil
	}

	return false, fmt.Errorf("error condition operator %d", g.op)
}

func (g *group) String() string {
	parts := make([]string, len(g.cond))
	for i, c := range g.cond {
		parts[i] = formatCondition(c)
	}
	return fmt.Sprintf("%s(%s)", g.op, strings.Join(parts, ", "))
}

// node is a Condition implemented by link of Condition(s).
type node struct {
	cond Condition
	op   Operator
	next *node
}

func (n *node) Matches(ctx Context) (bool, error) {

	if n.cond == nil {
		return true, nil
	}

	ok, err := n.cond.Matches(ctx)
	if err != nil {
		return false, err
	}

	if n.next == nil {
		return ok, nil
	} else if n.next.cond == nil {
		return false, errors.New("no condition in last node")
	}

	switch n.op {
	case Or:
		if ok {
			return ok, nil
		} else {
			return n.next.Matches(ctx)
		}
	case And:
		if ok {
			return n.next.Matches(ctx)
		} else {
			return false, nil
		}
	}

	return false, fmt.Errorf("error condition operator %d", n.op)
}

func (n *node) String() string {
	if n.cond == nil {
		return ""
	}
	if n.next == nil || n.next.cond == nil {
		return formatCondition(n.cond)
	}
	return fmt.Sprintf("(%s %s %s)", formatCondition(n.cond), n.op, n.next.String())
}

// conditional is a Condition implemented by link of Condition(s).
type conditional struct {
	head *node
	curr *node
}

// New returns a Condition implemented by link of Condition(s).
func New() *conditional {
	n := &node{}
	return &conditional{head: n, curr: n}
}

func (c *conditional) Matches(ctx Context) (bool, error) {
	return c.head.Matches(ctx)
}

func (c *conditional) String() string {
	return c.head.String()
}

// Or sets a Or operator.
func (c *conditional) Or() *conditional {
	n := &node{}
	c.curr.op = Or
	c.curr.next = n
	c.curr = n
	return c
}

// And sets a And operator.
func (c *conditional) And() *conditional {
	n := &node{}
	c.curr.op = And
	c.curr.next = n
	c.curr = n
	return c
}

// On returns a conditional that starts with one Condition.
func On(cond Condition) *conditional {
	return New().On(cond)
}

// On adds one Condition.
func (c *conditional) On(cond Condition) *conditional {
	if c.curr.cond != nil {
		c.And()
	}
	c.curr.cond = cond
	return c
}

type PropertyOption func(*onProperty)

// MatchIfMissing sets a Condition to return true when property doesn't exist.
func MatchIfMissing() PropertyOption {
	return func(c *onProperty) {
		c.matchIfMissing = true
	}
}

// HavingValue sets a Condition to return true when property value equals to havingValue.
func HavingValue(havingValue string) PropertyOption {
	return func(c *onProperty) {
		c.havingValue = havingValue
	}
}

// OnProperty returns a conditional that starts with a Condition that checks a property
// and its value.
func OnProperty(name string, options ...PropertyOption) *conditional {
	return New().OnProperty(name, options...)
}

// OnProperty adds a Condition that checks a property and its value.
func (c *conditional) OnProperty(name string, options ...PropertyOption) *conditional {
	cond := &onProperty{name: name}
	for _, option := range options {
		option(cond)
	}
	return c.On(cond)
}

// OnMissingProperty returns a conditional that starts with a Condition that returns
// true when property doesn't exist.
func OnMissingProperty(name string) *conditional {
	return New().OnMissingProperty(name)
}

// OnMissingProperty adds a Condition that returns true when property doesn't exist.
func (c *conditional) OnMissingProperty(name string) *conditional {
	return c.On(&onMissingProperty{name: name})
}

// OnBean returns a conditional that starts with a Condition that returns true when
// finding more than one beans.
func OnBean(selector BeanSelector) *conditional {
	return New().OnBean(selector)
}

// OnBean adds a Condition that returns true when finding more than one beans.
func (c *conditional) OnBean(selector BeanSelector) *conditional {
	return c.On(&onBean{selector: selector})
}

// OnMissingBean returns a conditional that starts with a Condition that returns
// true when finding no beans.
func OnMissingBean(selector BeanSelector) *conditional {
	return New().OnMissingBean(selector)
}

// OnMissingBean adds a Condition that returns true when finding no beans.
func (c *conditional) OnMissingBean(selector BeanSelector) *conditional {
	return c.On(&onMissingBean{selector: selector})
}

// OnSingleBean returns a conditional that starts with a Condition that returns
// true when finding only one bean.
func OnSingleBean(selector BeanSelector) *conditional {
	return New().OnSingleBean(selector)
}

// OnSingleBean adds a Condition that returns true when finding only one bean.
func (c *conditional) OnSingleBean(selector BeanSelector) *conditional {
	return c.On(&onSingleBean{selector: selector})
}

// OnExpression returns a conditional that starts with a Condition that returns
// true when an expression returns true.
func OnExpression(expression string) *conditional {
	return New().OnExpression(expression)
}

// OnExpression adds a Condition that returns true when an expression returns true.
func (c *conditional) OnExpression(expression string) *conditional {
	return c.On(&onExpression{expression: expression})
}

// OnMatches returns a conditional that starts with a Condition that returns true
// when function returns true.
func OnMatches(fn func(ctx Context) (bool, error)) *conditional {
	return New().OnMatches(fn)
}

// OnMatches adds a Condition that returns true when function returns true.
func (c *conditional) OnMatches(fn func(ctx Context) (bool, error)) *conditional {
	return c.On(FuncCond(fn))
}

// OnProfile returns a conditional that starts with a Condition that returns true
// when property value equals to profile.
func OnProfile(profile string) *conditional {
	return New().OnProfile(profile)
}

// OnProfile adds a Condition that returns true when property value equals to profile.
func (c *conditional) OnProfile(profile string) *conditional {
	return c.On(&onProfile{profile: profile})
}
