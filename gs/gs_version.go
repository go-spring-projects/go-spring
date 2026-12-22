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
	"runtime/debug"
	"strings"
)

const Website = "https://go-spring.dev"

var Version = "v0.0.0"

var Banner = `
  ______  _____      _______  _____   ______ _____ __   _  ______
 |  ____ |     | ___ |______ |_____] |_____/   |   | \  | |  ____
 |_____| |_____|     ______| |       |    \_ __|__ |  \_| |_____|
`

func init() {
	if buildInfo, ok := debug.ReadBuildInfo(); ok {
		if strings.HasPrefix(buildInfo.Main.Path, "go-spring.dev/spring") && buildInfo.Main.Version != "" && buildInfo.Main.Version != "(devel)" {
			Version = buildInfo.Main.Version
			return
		}
		for _, pkg := range buildInfo.Deps {
			if strings.HasPrefix(pkg.Path, "go-spring.dev/spring") {
				Version = pkg.Version
				break
			}
		}
	}
}
