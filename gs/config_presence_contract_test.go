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
	"context"
	"os"
	"path/filepath"
	"testing"

	"go-spring.dev/spring/gs/cond"
	"go-spring.dev/spring/internal/utils/assert"
)

// TestYAMLSectionPresenceContractEndToEnd locks down the end-to-end IoC behavior
// for YAML empty section switches, null values, and explicit empty strings across
// all 5 configuration layers (base YAML, profile YAML, app.Property, GS_* env, -D).
func TestYAMLSectionPresenceContractEndToEnd(t *testing.T) {
	dir := t.TempDir()

	baseYAML := `
middlewares:
  prometheus:
  validator:
    # filtered-sensitive-rules:
    #   - chatting-text
    # user-input-turned-off: false
  authenticator:
  roles-validator:
  overload-shedder:
    cpu-threshold: 85
# disabled-middleware:
port: null
bare_timeout:
sysmon:
  memory:
    limit: ""
`
	profileYAML := `
admin:
keychain:
pusher:
ranking:
middlewares:
  overload-shedder:
`
	assert.Nil(t, os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(baseYAML), 0o600))
	assert.Nil(t, os.WriteFile(filepath.Join(dir, "application-bizapp.yaml"), []byte(profileYAML), 0o600))

	app := NewApp(
		WithoutBanner(),
		WithEnv([]string{"GS_ENV_OVERRIDE_FROM_NULL=from-env"}),
		WithArgs([]string{"app", "-Dcmd.override.from.null=from-cmd"}),
	)
	assert.Nil(t, app.Property("spring.config.locations", dir))
	assert.Nil(t, app.Property("spring.config.profiles", "bizapp"))
	assert.Nil(t, app.Property("env.override.from.null", nil))
	assert.Nil(t, app.Property("cmd.override.from.null", nil))
	assert.Nil(t, app.Property("prop.empty.override", ""))

	type flagBean struct{ Name string }
	type validatorOptions struct {
		TurnedOff bool     `value:"${user-input-turned-off:=false}"`
		Rules     []string `value:"${filtered-sensitive-rules:=}"`
	}
	type resultHolder struct {
		Prometheus     *flagBean        `autowire:"mw-prometheus?"`
		Validator      *flagBean        `autowire:"mw-validator?"`
		Authenticator  *flagBean        `autowire:"mw-authenticator?"`
		RolesValidator *flagBean        `autowire:"mw-roles-validator?"`
		Disabled       *flagBean        `autowire:"mw-disabled?"`
		Admin          *flagBean        `autowire:"svc-admin?"`
		Keychain       *flagBean        `autowire:"svc-keychain?"`
		Pusher         *flagBean        `autowire:"svc-pusher?"`
		Ranking        *flagBean        `autowire:"svc-ranking?"`
		ExprPresent    *flagBean        `autowire:"expr-present?"`
		HavingTrue     *flagBean        `autowire:"having-true?"`
		MissingMatch   *flagBean        `autowire:"missing-match?"`
		ValidatorOpts  validatorOptions `value:"${middlewares.validator}"`
		CPUThreshold   int              `value:"${middlewares.overload-shedder.cpu-threshold}"`
		Port           int              `value:"${port:=8080}"`
		BareTimeout    string           `value:"${bare_timeout:=3s}"`
		MemoryLimit    string           `value:"${sysmon.memory.limit:=512MiB}"`
		PropEmpty      string           `value:"${prop.empty.override:=fallback}"`
		EnvOverride    string           `value:"${env.override.from.null:=fallback}"`
		CmdOverride    string           `value:"${cmd.override.from.null:=fallback}"`
	}

	h := &resultHolder{}
	app.Object(h)

	// Empty / commented-out sections MUST match cond.OnProperty.
	app.Object(&flagBean{"prometheus"}).Name("mw-prometheus").On(cond.OnProperty("middlewares.prometheus"))
	app.Object(&flagBean{"validator"}).Name("mw-validator").On(cond.OnProperty("middlewares.validator"))
	app.Object(&flagBean{"authenticator"}).Name("mw-authenticator").On(cond.OnProperty("middlewares.authenticator"))
	app.Object(&flagBean{"roles-validator"}).Name("mw-roles-validator").On(cond.OnProperty("middlewares.roles-validator"))
	app.Object(&flagBean{"disabled"}).Name("mw-disabled").On(cond.OnProperty("middlewares.disabled-middleware"))
	app.Object(&flagBean{"admin"}).Name("svc-admin").On(cond.OnProperty("admin"))
	app.Object(&flagBean{"keychain"}).Name("svc-keychain").On(cond.OnProperty("keychain"))
	app.Object(&flagBean{"pusher"}).Name("svc-pusher").On(cond.OnProperty("pusher"))
	app.Object(&flagBean{"ranking"}).Name("svc-ranking").On(cond.OnProperty("ranking"))

	// OnExpression has()/prop()/val() MUST see empty YAML sections and respect null vs explicit "".
	app.Object(&flagBean{"expr"}).Name("expr-present").
		On(cond.OnExpression(`has("middlewares.prometheus") && has("pusher") && !has("middlewares.disabled-middleware") && val("port", "8080") == 8080 && prop("sysmon.memory.limit", "512MiB") == ""`))

	// HavingValue("true") MUST NOT falsely match a bare/null key.
	app.Object(&flagBean{"having"}).Name("having-true").
		On(cond.OnProperty("middlewares.prometheus", cond.HavingValue("true")))

	// MatchIfMissing still works on bare key and missing key.
	app.Object(&flagBean{"missing-ok"}).Name("missing-match").
		On(cond.OnProperty("middlewares.disabled-middleware", cond.MatchIfMissing()))

	assert.Nil(t, app.Start(context.Background()))
	defer func() { _ = app.Stop(context.Background()) }()

	// Every configured bare/commented section registered.
	assert.NotNil(t, h.Prometheus)
	assert.NotNil(t, h.Validator)
	assert.NotNil(t, h.Authenticator)
	assert.NotNil(t, h.RolesValidator)
	assert.NotNil(t, h.Admin)
	assert.NotNil(t, h.Keychain)
	assert.NotNil(t, h.Pusher)
	assert.NotNil(t, h.Ranking)
	assert.NotNil(t, h.ExprPresent)
	assert.NotNil(t, h.MissingMatch)

	// Unconfigured key & unmatched HavingValue did NOT register.
	assert.Nil(t, h.Disabled)
	assert.Nil(t, h.HavingTrue)

	// Struct binding on commented-out section uses field defaults.
	assert.Equal(t, h.ValidatorOpts.TurnedOff, false)
	assert.Equal(t, h.ValidatorOpts.Rules, []string{})

	// Profile bare section did not wipe base map subkeys.
	assert.Equal(t, h.CPUThreshold, 85)

	// Null / bare scalar keys fell back to defaults; explicit "" overrode defaults.
	assert.Equal(t, h.Port, 8080)
	assert.Equal(t, h.BareTimeout, "3s")
	assert.Equal(t, h.MemoryLimit, "")
	assert.Equal(t, h.PropEmpty, "")

	// Higher layers (env / -D) override null Layer-3 properties cleanly.
	assert.Equal(t, h.EnvOverride, "from-env")
	assert.Equal(t, h.CmdOverride, "from-cmd")

	// Runtime app.Properties() preserves exact null vs explicit empty semantics.
	assert.True(t, app.Properties().Has("middlewares.prometheus"))
	_, ok := app.Properties().Lookup("port")
	assert.False(t, ok)
	val, ok := app.Properties().Lookup("sysmon.memory.limit")
	assert.True(t, ok)
	assert.Equal(t, val, "")

	// NewAppConfiguration default env/args sources load cleanly and copyProps reports conflicts.
	cfg := NewAppConfiguration(&memLocator{})
	props := assert.Must(NewAppConfiguration(&memLocator{}).LoadProps(nil))
	assert.Nil(t, cfg.Load(props))
	conflict := assert.Must(NewAppConfiguration(&memLocator{}).LoadProps(nil))
	assert.Nil(t, conflict.Set("scalar", "v"))
	srcConflict := assert.Must(NewAppConfiguration(&memLocator{}).LoadProps(nil))
	assert.Nil(t, srcConflict.Set("scalar.sub", nil))
	assert.Error(t, copyProps(conflict, srcConflict), "property 'scalar' is a value")
}
