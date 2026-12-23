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
	"testing"

	"go-spring.dev/spring/internal/utils/assert"
)

var empty = &emptyValidator{}

func init() {
	Register("empty", empty)
}

type emptyValidator struct {
	count int
}

func (d *emptyValidator) reset() {
	d.count = 0
}

func (d *emptyValidator) Field(tag string, i any) error {
	d.count++
	return nil
}

func TestValidateField(t *testing.T) {
	empty.reset()
	i := 6

	err := Validate("empty:\"\"", i)
	assert.Nil(t, err)
	assert.Equal(t, empty.count, 1)

	err = Validate("expr:\"$>=3\"", i)
	assert.Nil(t, err)

	err = Validate("expr:\"$<3\"", i)
	assert.Error(t, err, "validate failed on \"\\$<3\" for value 6")

	err = Validate("expr:\"$<3\"", "abc")
	assert.Error(t, err, "invalid operation\\: string \\< int \\(1:2\\)")
}

func TestValidateStruct(t *testing.T) {
	type testForm struct {
		Age     int `expr:"$>=18"`
		Summary struct {
			Weight int `expr:"$>100"`
		}
		Skip       *struct{}
		unexported struct{}
	}

	tf1 := testForm{Age: 18}
	tf1.Summary.Weight = 101
	err := ValidateStruct(tf1)
	assert.Nil(t, err)

	tf2 := testForm{Age: 17}
	err = ValidateStruct(tf2)
	assert.Error(t, err, "validate failed on \"\\$>=18\" for value 17")

	tf3 := testForm{Age: 18}
	err = ValidateStruct(tf3)
	assert.Error(t, err, "validate failed on \"\\$>100\" for value 0")

	// pointer to struct & nil interface & nil pointer & non-struct & nested pointer/slice/map structs
	assert.Nil(t, ValidateStruct(nil))
	var nilForm *testForm
	assert.Nil(t, ValidateStruct(nilForm))
	assert.Nil(t, ValidateStruct(&tf1))
	assert.Error(t, ValidateStruct(123), "int: is not a struct")

	type nestedContainerForm struct {
		Inner *testForm
		List  []*testForm
		Items map[string]testForm
	}
	assert.Nil(t, ValidateStruct(&nestedContainerForm{
		Inner: &tf1,
		List:  []*testForm{&tf1, nil},
		Items: map[string]testForm{"ok": tf1},
	}))
	assert.Error(t, ValidateStruct(&nestedContainerForm{Inner: &tf2}), "validate failed on \"\\$>=18\" for value 17")
	assert.Error(t, ValidateStruct(&nestedContainerForm{List: []*testForm{&tf2}}), "validate failed on \"\\$>=18\" for value 17")
	assert.Error(t, ValidateStruct(&nestedContainerForm{Items: map[string]testForm{"bad": tf2}}), "validate failed on \"\\$>=18\" for value 17")

	// deterministic multi-validator execution & Register(name, nil) removal
	assert.Nil(t, Validate(`expr:"$>=10" empty:""`, 10))
	Register("temp-nil", nil)
	assert.Nil(t, Validate(`temp-nil:"anything"`, 10))

	// self-referential cyclic struct does not stack overflow
	type cyclicNode struct {
		Val  int `expr:"$>0"`
		Next *cyclicNode
	}
	node := &cyclicNode{Val: 1}
	node.Next = node
	assert.Nil(t, ValidateStruct(node))
	assert.Nil(t, ValidateStruct(*node))

	// non-bool expr error
	err = Validate("expr:\"$+1\"", 1)
	assert.Error(t, err, "doesn't return bool")

	// repeated validation hits compiled program cache
	for k := 0; k < 5; k++ {
		assert.Nil(t, Validate("expr:\"$>=10\"", 10+k))
	}
}

func BenchmarkExprValidator(b *testing.B) {
	const tag = `expr:"$>=18 && $<=120"`
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := Validate(tag, 25); err != nil {
			b.Fatal(err)
		}
	}
}
