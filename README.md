# Go-Spring

[![Go Reference][1]][2] [![Build Status][7]][8] [![Codecov][9]][10] [![Release][5]][6] [![license-Apache 2][3]][4]

[1]: https://pkg.go.dev/badge/go-spring.dev/spring.svg
[2]: https://pkg.go.dev/go-spring.dev/spring
[3]: https://img.shields.io/badge/license-Apache%202-blue.svg
[4]: LICENSE
[5]: https://img.shields.io/github/v/release/go-spring-projects/go-spring?color=orange
[6]: https://github.com/go-spring-projects/go-spring/releases/latest
[7]: https://github.com/go-spring-projects/go-spring/actions/workflows/go.yml/badge.svg?branch=master
[8]: https://github.com/go-spring-projects/go-spring/actions?query=branch%3Amaster
[9]: https://codecov.io/gh/go-spring-projects/go-spring/graph/badge.svg?token=BQ6OKWWOF0
[10]: https://codecov.io/gh/go-spring-projects/go-spring

<img align="right" width="159px" src="logo.svg"/>

`Go-Spring` aims to empower Go programmers with an ergonomic, Java `Spring`-inspired IoC and configuration framework, focused on simplicity, safety, and reliability.

This project's initial code was forked from [go-spring/go-spring](https://github.com/go-spring/go-spring) created by [lvan100](https://github.com/lvan100).

English | [中文](README_CN.md)

### Install

Requires **Go 1.23+**:

```bash
go get go-spring.dev/spring@latest
```

### Features
* **IoC Container**: Reflection-based Inversion of Control (IoC) container supporting struct pointers, interfaces, functions, and channels as beans, with struct tag injection (`autowire` / `inject`), constructor injection (`Provide`), configuration classes (`Configuration`), and clear Go-stack-trace wiring errors.
* **Flexible Configuration Management**: Inspired by Spring's `@Value`, binds properties from YAML, TOML, Java `.properties`, programmatic `Property()`, `GS_*` environment variables, and `-D` CLI flags into primitives, slices, maps, and nested structs with explicit 5-layer priority.
* **Property Validation**: Built-in `expr` tag validator (powered by [expr-lang/expr](https://github.com/expr-lang/expr)) plus extensible custom validators (`conf.Register`) and recursive struct validation (`conf.ValidateStruct`).
* **Structured Logging (`log/slog`)**: Built-in named logger injection (`logger:""`) powered by Go's standard `log/slog`, supporting both global and per-`App` isolated logger registries.
* **Dynamic Property Refreshing**: Concurrency-safe, transactional runtime property updates (`dync`) supporting primitives, `dync.Array[T]`, `dync.Map[K, V]`, and generic `dync.Value[T]`.
* **Dependency-Ordered Lifecycle**: Deterministic `OnInit` / `OnAppStart` in dependency order, reverse-order `OnAppStop` / `OnDestroy` on shutdown, automatic reverse-order rollback on `Refresh` failure, and container-managed goroutines (`gs.Go`).

### IoC Container

In Go-Spring, **struct pointers (`*T`), interfaces, functions, and channels** can be registered as beans in the IoC container; slices and maps of bean types can be used as collection autowire receivers.

| Java Spring                           | Go-Spring                |
|:--------------------------------------|:-------------------------|
| `@Value`                              | `value:"${}"`            |
| `@Autowired` `@Qualifier` `@Required` | `autowire:"?"`           |
| `@Configurable`                       | `Wire()`                 |
| `@Configuration`                      | `Configuration()`        |
| `@Profile`                            | `cond.OnProfile()`       |
| `@Primary`                            | `Primary()`              |
| `@DependsOn`                          | `DependsOn()`            |
| `@ConstructorBinding`                 | `Provide()`              |
| `@ComponentScan` `@Indexed`           | Package Import           |
| `@Conditional`                        | `cond.OnMatches()`       |
| `@ConditionalOnExpression`            | `cond.OnExpression()`    |
| `@ConditionalOnProperty`              | `cond.OnProperty()`      |
| `@ConditionalOnBean`                  | `cond.OnBean()`          |
| `@ConditionalOnMissingBean`           | `cond.OnMissingBean()`   |
| `@ConditionalOnClass`                 | Not Needed               |
| `@ConditionalOnMissingClass`          | Not Needed               |
| `@Lookup`                             | ——                       |

### Getting Started

> Go does not have runtime annotations, so beans are registered in code (typically in `init()` or a `gs.Module`). Remember to blank-import packages (`import _ "..."`) whose `init()` registers beans so the Go compiler includes them.

#### Hello World

```go
package main

import (
	"context"
	"log/slog"

	"go-spring.dev/spring/gs"
)

type MyApp struct {
	Logger *slog.Logger `logger:""`
}

func (m *MyApp) OnInit(ctx context.Context) error {
	m.Logger.Info("Hello world")
	return nil
}

func main() {
	// register object bean
	gs.Object(new(MyApp))

	// run go-spring boot app (blocks until SIGINT/SIGTERM or gs.Shutdown)
	if err := gs.Run(); err != nil {
		panic(err)
	}
}

// Output:
// time=2026-01-01T12:00:00.000+08:00 level=INFO source=main.go:15 msg="Hello world" logger=go-spring
```

#### Bean Registration

Go-Spring supports three registration styles, all returning `*gs.BeanDefinition` for chaining `.Name(...)`, `.Primary()`, `.Order(...)`, `.Export(...)`, `.Init(...)`, `.Destroy(...)`, `.DependsOn(...)`, and `.On(...)`:

```go
package mypkg

import (
	"go-spring.dev/spring/gs"
	"go-spring.dev/spring/gs/cond"
)

type Foo struct{}
type Bar struct{ Foo *Foo }

type MyConfiguration struct {
	Prefix string `value:"${app.prefix:=demo}"`
}

func (c *MyConfiguration) NewFoo() *Foo {
	return &Foo{}
}

func (c *MyConfiguration) NewBar(foo *Foo) (*Bar, error) {
	return &Bar{Foo: foo}, nil
}

func (c *MyConfiguration) NewCustom() *gs.BeanDefinition {
	return gs.NewBean(&Foo{}).Name("custom-foo").Primary()
}

func init() {
	// 1. Register an existing object bean
	gs.Object(&Foo{}).Name("default-foo")

	// 2. Register a constructor bean (supports arg.Value, arg.Option, "${prop}", etc.)
	gs.Provide(func(foo *Foo) *Bar { return &Bar{Foo: foo} }).
		On(cond.OnProfile("dev"))

	// 3. Register a configuration struct: scans all exported New* methods.
	// Every New* method must return (bean), (bean, error), (*BeanDefinition),
	// or (*BeanDefinition, error); unrecognized New* signatures fail fast with a panic.
	gs.Configuration(new(MyConfiguration))
}
```

> Tip: If you need runtime container lookups (`Get`, `Wire`, `Invoke`) after `Refresh`, inject `Ctx gs.Context` with `` `autowire:""` `` into a bean; otherwise the container auto-clears temporary wiring metadata after startup to save memory.

#### Standalone `App` vs Global `gs.Run`

* **Global boot entrypoint (`gs.Run` / `gs.RunContext`)**: Out-of-the-box blocking runner with OS signal handling (`SIGINT` / `SIGTERM`; a second signal immediately restores default OS termination), plus `gs.Ready()`, `gs.Shutdown(...)`, `gs.Properties()`, and `gs.Use(...)`.
* **Standalone non-blocking `*gs.App` (`gs.NewApp`)**: Self-contained instance with isolated config, container, and logger registry — ideal for unit tests, multiple runtimes, or custom lifecycle orchestration:

```go
app := gs.NewApp(
	gs.WithoutSystemEnv(),
	gs.WithoutCmdArgs(),
	gs.WithoutBanner(),
	// Optional: gs.WithResourceLocator(...), gs.WithEnv(...), gs.WithArgs(...),
	// gs.WithBanner(...), gs.WithLogger(...)
)

app.Use(func(c gs.Container) {
	_ = c.Property("app.name", "demo")
	c.Object(new(MyApp))
})

if err := app.Start(ctx); err != nil {
	panic(err)
}
defer app.Stop(context.Background())
```

#### Tag Syntax

Property binding and dependency injection are declared using struct field tags.

##### Property Binding

Binds properties into primitive types, maps, slices, and nested structs. The `value` tag has the form `` `value:"${key:=default}"` ``, where `key` is the property name and `default` is the optional fallback value.

![binding](binding.svg)

##### Dependency Injection

Injects matching beans by type, name, or collection selector using the `autowire` (or `inject`) tag, supporting optional injection (`?`), lazy resolution (`,lazy`), and ordered collection injection (`a,*,b`).

![autowire](autowire.svg)

### Conditional Registration

Control whether a bean is active during container refresh via `go-spring.dev/spring/gs/cond`:

```go
cond.OnBean(selector)                                 // active when matching bean exists
cond.OnMissingBean(selector)                          // active when no matching bean exists
cond.OnSingleBean(selector)                           // active when exactly one matching bean exists
cond.OnProperty(name, options...)                     // options: cond.HavingValue(v), cond.MatchIfMissing()
cond.OnMissingProperty(name)                          // active when property does not exist
cond.OnProfile(profile)                               // supports comma-separated multi-profiles in spring.config.profiles
cond.OnExpression(expression)                         // expr-lang/expr with helpers: has(k), prop(k, def...), val(k, def...), hasBean(sel)
cond.OnMatches(func(ctx cond.Context) (bool, error))  // custom condition predicate
```

Conditions can be composed with `cond.Not(c)`, `cond.Group(op, ...)`, and chained `.And()` / `.Or()`:

```go
// Enable when a property is configured (or matches a specific value)
gs.Provide(NewRedisClient).On(cond.OnProperty("redis.addr"))
gs.Provide(NewCache).On(
	cond.OnProfile("prod").And().
		OnProperty("cache.enabled", cond.HavingValue("true")),
)

// Register a fallback implementation only when no custom bean exists
gs.Provide(NewDefaultCache).On(cond.OnMissingBean((*Cache)(nil)))
```

For multi-property thresholds, enum sets (`in`), string matching (`startsWith`/`endsWith`), or mixing properties with bean checks, use `cond.OnExpression` (powered by `expr-lang/expr`):

- `has(key)` — whether a property key exists
- `prop(key, def...)` — raw string property value (with optional default)
- `val(key, def...)` — auto-typed value (`bool`, `int64`, `uint64`, `float64`, or `string`; `"0"`/`"1"` remain integers)
- `hasBean(selector)` — whether a matching bean exists (by name `"myBean"` or by type `"pkg/path/pkg.Type:"`)

```go
// 1. Numeric thresholds across multiple properties
gs.Provide(NewLocalCache).On(
	cond.OnExpression(`val("cache.max-items", "0") > 0 && val("cache.ttl-seconds", "0") >= 10`),
)

// 2. Enum / environment filtering
gs.Provide(NewAuditInterceptor).On(
	cond.OnExpression(`prop("spring.config.profiles") in ["prod", "staging"] && val("audit.enabled", "true")`),
)

// 3. Driver / mode selection by string prefix or suffix
gs.Provide(NewPostgresDB).On(cond.OnExpression(`prop("db.dsn") startsWith "postgres://"`))
gs.Provide(NewMySQLDB).On(cond.OnExpression(`prop("db.dsn") startsWith "mysql://"`))

// 4. Multi-source OR & property + bean combination
gs.Provide(NewDistributedLock).On(
	cond.OnExpression(`has("redis.endpoints") || has("etcd.endpoints")`),
)
gs.Provide(NewMetrics).On(
	cond.OnExpression(`val("metrics.port", "0") > 0 && hasBean("net/http/http.Server:")`),
)
```

> Tip: Set `GS_SPRING_DEBUG=true` (or `-D spring.debug=true`) at startup to print the Condition Evaluation Report showing every matched and filtered bean along with the exact condition reason.

### Property Sources

Go-Spring loads `.properties`, `.yaml`/`.yml`, and `.toml`/`.tml` files from `./config/` by default, merging configuration across **5 priority layers** (from lowest to highest — later layers override earlier ones):

1. `./config/application.{properties|yaml|yml|toml|tml}`
2. `./config/application-{profile}.{properties|yaml|yml|toml|tml}`
3. Programmatic properties via `app.Property(...)` / `gs.Property(...)`
4. Environment variables prefixed with `GS_` (lowercased, `_` converted to `.`, e.g. `GS_DB_HOST=127.0.0.1` -> `db.host=127.0.0.1`)
5. Command-line arguments `-D key=value`, `-Dkey=value`, or `-D key` (defaults to `"true"`)

#### Built-in Properties

| Property Key                   | Default                                 | Description                                                                 |
|:-------------------------------|:----------------------------------------|:----------------------------------------------------------------------------|
| `spring.config.locations`      | `config/`                               | Comma-separated config directories (can be set in layers 3–5)               |
| `spring.config.profiles`       | `""`                                    | Comma-separated active profiles, e.g. `dev,local` (can be set in layers 3–5)|
| `spring.config.extensions`     | `.properties,.yaml,.yml,.toml,.tml`     | Supported config file extensions                                            |
| `spring.config.banner`         | `true`                                  | Whether to print the startup banner                                         |
| `spring.debug`                 | `false`                                 | Print the Condition Evaluation Report on startup (`GS_SPRING_DEBUG=true`)   |
| `spring.app.shutdown-timeout`  | `30s`                                   | Default timeout applied to `OnAppStop` when `Stop(ctx)` has no deadline     |

> Note: Explicitly configured empty strings (`""`) override default values (`${key:=default}`), whereas YAML `null` or omitted values fall back to the default.

```go
type DBOptions struct {
	UserName string `value:"${username}"`
	Password string `value:"${password}"`
	IP       string `value:"${ip}"`
	Port     string `value:"${port}"`
	DB       string `value:"${db}"`
}

type DbConfig struct {
	DB []DBOptions `value:"${db}"`
}
```

The struct above binds cleanly from the following YAML configuration:

```yaml
db:
  -
    username: root
    password: 123456
    ip: 1.1.1.1
    port: 3306
    db: db1
  -
    username: root
    password: 123456
    ip: 1.1.1.1
    port: 3306
    db: db2
```

### Property Validation

Go-Spring includes a built-in `expr` tag validator (using `$` for the field value) and also lets you register custom validators via `conf.Register`. Validation runs during property binding and can also be called directly via `conf.ValidateStruct(s)` (recursively validates nested structs, pointers, slices/arrays, and maps).

```go
// Built-in expr validator (no extra registration needed):
type ServerOptions struct {
	Port int    `value:"${port:=8080}" expr:"$>=1024 && $<=65535"`
	Name string `value:"${name}" expr:"len($) > 0"`
}
```

You can also plug in third-party validators such as [go-validator/validator](https://github.com/go-validator/validator):

```go
package main

import (
	"context"
	"fmt"
	"log/slog"

	"go-spring.dev/spring/conf"
	"go-spring.dev/spring/gs"
	"gopkg.in/validator.v2"
)

const validatorTagName = "validate"

type validatorWrapper struct {
	validator *validator.Validator
}

func (v *validatorWrapper) Field(tag string, i any) error {
	if 0 == len(tag) {
		return nil
	}
	return v.validator.Valid(i, tag)
}

func init() {
	conf.Register(validatorTagName, &validatorWrapper{validator: validator.NewValidator().WithTag(validatorTagName)})
}

//--------------------------------------------------------------------------

type DBOptions struct {
	UserName string `value:"${username}"`
	Password string `value:"${password}"`
	IP       string `value:"${ip}"`
	Port     int32  `value:"${port}" validate:"min=1024,max=65535"`
	DB       string `value:"${db}" validate:"nonzero"`
}

type MysqlDatabase struct {
	Logger  *slog.Logger `logger:""`
	Options DBOptions    `value:"${db}"`
}

func (md *MysqlDatabase) OnInit(ctx context.Context) error {
	md.Logger.Info("mysql connection summary",
		"url", fmt.Sprintf("mysql://%s:%s@%s:%d/%s", md.Options.UserName, md.Options.Password, md.Options.IP, md.Options.Port, md.Options.DB))
	return nil
}

func main() {

	gs.Property("db.username", "admin")
	gs.Property("db.password", "123456")
	gs.Property("db.ip", "127.0.0.1")
	gs.Property("db.port", "0") // triggers validation failure
	gs.Property("db.db", "test")

	gs.Object(new(MysqlDatabase))

	if err := gs.Run(); nil != err {
		panic(err)
	}
}

// Output:
// panic: container refresh failed: bind MysqlDatabase.Options error: validate MysqlDatabase.Options.Port error: less than min
// main.MysqlDatabase.Options
// 	/projects/go-project/gocase/validator/main.go:58
```

### Dynamic Properties

`dync` provides concurrency-safe, transactional runtime property refreshing (if any field fails to bind/validate during `Refresh`, all fields roll back atomically). Available types include `dync.Bool`, `dync.Int32`, `dync.Int64`, `dync.Uint32`, `dync.Uint64`, `dync.Float32`, `dync.Float64`, `dync.String`, `dync.Duration`, `dync.Time`, `dync.Array[T]`, `dync.Map[K, V]`, and generic `dync.Value[T]`.

```go
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"go-spring.dev/spring/dync"
	"go-spring.dev/spring/gs"
)

type Handler struct {
	Open dync.Bool `value:"${server.open:=true}"`
}

func (h *Handler) OnInit(ctx context.Context) error {

	http.HandleFunc("/server/status", func(writer http.ResponseWriter, request *http.Request) {
		if !h.Open.Value() {
			http.Error(writer, "server closed", http.StatusNotAcceptable)
			return
		}

		fmt.Fprint(writer, "server running")
	})
	return nil
}

type Server struct {
	Logger *slog.Logger `logger:""`
}

func (s *Server) OnInit(ctx context.Context) error {

	props := gs.Properties()

	http.HandleFunc("/server/status/open", func(writer http.ResponseWriter, request *http.Request) {
		_ = props.Set("server.open", "true")
		s.Logger.Info("server opened")
	})

	http.HandleFunc("/server/status/close", func(writer http.ResponseWriter, request *http.Request) {
		_ = props.Set("server.open", "false")
		s.Logger.Info("server closed")
	})

	go func() {
		_ = http.ListenAndServe(":7878", nil)
	}()

	return nil
}

func main() {

	gs.Object(new(Handler))
	gs.Object(new(Server))

	if err := gs.Run(); nil != err {
		panic(err)
	}
}

// Output:
//
// $ curl http://127.0.0.1:7878/server/status
// server running
//
// $ curl http://127.0.0.1:7878/server/status/close
//
// $ curl http://127.0.0.1:7878/server/status
// server closed
//
// $ curl http://127.0.0.1:7878/server/status/open
//
// $ curl http://127.0.0.1:7878/server/status
// server running
```

### Structured Logger

Automatically injects named loggers backed by Go's standard [log/slog](https://pkg.go.dev/log/slog). Loggers can be registered globally via `gs.SetLogger` or scoped to an individual `App` via `gs.WithLogger` / `app.SetLogger`.

```go
package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"

	"go-spring.dev/spring/gs"
)

func init() {
	type Logger struct {
		Level   string `value:"${level:=debug}"`
		File    string `value:"${file:=}"`
		Console bool   `value:"${console:=false}"`
		Primary bool   `value:"${primary:=false}"`
	}

	/*
	   logger:
	     # application logger.
	     app:
	       level: debug
	       file: /your/path/app.log
	       console: false
	       primary: true

	     # system logger.
	     sys:
	       level: info
	       file: /your/path/sys.log
	       console: true

	     # trace logger.
	     trace:
	       level: info
	       file: /your/path/trace.log
	       console: false
	*/

	gs.OnProperty("logger", func(loggers map[string]Logger) {
		for name, logger := range loggers {
			var logWriter = io.Discard

			// write log to file
			if len(logger.File) > 0 {
				file, err := os.OpenFile(logger.File, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
				if nil != err {
					panic(err)
				}
				logWriter = file
			}

			// combine with console
			if logger.Console {
				if logWriter != io.Discard {
					logWriter = io.MultiWriter(os.Stdout, logWriter)
				} else {
					logWriter = os.Stdout
				}
			}

			// configure logger level
			var level slog.LevelVar
			switch strings.ToLower(logger.Level) {
			case "info":
				level.Set(slog.LevelInfo)
			case "warn":
				level.Set(slog.LevelWarn)
			case "error":
				level.Set(slog.LevelError)
			default:
				level.Set(slog.LevelDebug)
			}

			// register logger to go-spring
			gs.SetLogger(name, slog.New(slog.NewJSONHandler(logWriter, &slog.HandlerOptions{Level: &level})), logger.Primary)
		}
	})
}

type App struct {
	Logger      *slog.Logger `logger:""`
	SysLogger   *slog.Logger `logger:"sys"`
	TraceLogger *slog.Logger `logger:"${app.trace.logger:=trace}"`
}

func (app *App) OnInit(ctx context.Context) error {
	app.Logger.Info("hello primary logger")
	app.SysLogger.Info("hello system logger")
	app.TraceLogger.Info("hello trace logger")
	return nil
}

func main() {

	gs.Property("logger.app.level", "debug")
	gs.Property("logger.app.file", "./app.log")
	gs.Property("logger.app.console", "true")
	gs.Property("logger.app.primary", "true")

	gs.Property("logger.sys.level", "debug")
	gs.Property("logger.sys.file", "./sys.log")
	gs.Property("logger.sys.console", "true")

	gs.Property("logger.trace.level", "info")
	gs.Property("logger.trace.file", "./trace.log")
	gs.Property("logger.trace.console", "true")

	gs.Object(new(App))

	if err := gs.Run(); nil != err {
		panic(err)
	}
}

// Output:
// {"time":"2026-01-01T12:10:14.8040121+08:00","level":"INFO","msg":"hello primary logger","logger":"app"}
// {"time":"2026-01-01T12:10:14.8040121+08:00","level":"INFO","msg":"hello system logger","logger":"sys"}
// {"time":"2026-01-01T12:10:14.8040121+08:00","level":"INFO","msg":"hello trace logger","logger":"trace"}
```

### Dependency-Ordered Lifecycle & Events

Beans can implement lifecycle interfaces (or register hooks via `.Init(...)` / `.Destroy(...)`):

```go
type BeanInit interface {
	OnInit(ctx context.Context) error
}

type BeanDestroy interface {
	OnDestroy()
}

type AppEvent interface {
	OnAppStart(ctx context.Context)
	OnAppStop(ctx context.Context)
}
```

Execution order follows the resolved dependency graph:
1. **Startup**: `Init` / `OnInit` in dependency order -> `OnAppStart` in dependency order. If any bean fails during `Refresh`, already-initialized beans are automatically destroyed in reverse order.
2. **Shutdown**: `OnAppStop` in reverse dependency order (bounded by `spring.app.shutdown-timeout` if caller context has no deadline) -> cancel & wait for `gs.Go` goroutines -> `Destroy` / `OnDestroy` in reverse dependency order.

![order](event.svg)

### Web Starter

Import `_ "go-spring.dev/spring/web/starter"` to enable the built-in HTTP server starter (powered by `go-spring.dev/web`). When `http.addr` is configured, it automatically registers a primary `web.Router` and `*web.Server`, hooks `conf.ValidateStruct` into `web/binding`, starts the server on `OnAppStart`, and gracefully shuts it down on `OnAppStop`.

```go
import _ "go-spring.dev/spring/web/starter"
```

### Project Layout

This is the recommended layout for a medium-to-large `Go-Spring` application. Keeping packages well-structured helps avoid hidden dependencies and tangled global state as your codebase grows.

> If you are learning Go or building a small tool, a simpler flat layout is completely fine.

```
|-- cmd                             # main applications for this project.
|   |-- bizapp                      # your business app.
|       `-- main.go                 # main entrypoint.
|-- config                          # root directory of configuration files.
|   |-- application.yaml            # default configs.
|   `-- application-dev.yaml        # environment-specific configs.
|-- pkg                             # packages reusable by external applications.
|   |-- internal                    # private library code of pkg.
|   |-- api                         # protocol definition files (e.g. .proto).
|   |-- common                      # common code package.
|   |-- infra                       # infrastructure code package.
|   |-- services                    # service implementations.
|       |-- a-service               # implement service a.
|       |-- b-service               # implement service b.
|       `-- c-service               # implement service c.
|-- docs                            # design and user documents.
|-- tools                           # supporting tools for this project (e.g. protoc).
|-- scripts                         # build, install, and analysis scripts.
`-- Makefile                        # Makefile.
```

Recommended `main.go`:

```go
package main

import (
	"os"
	"strings"

	"github.com/urfave/cli/v2"
	"go-spring.dev/spring/gs"
)

//import _ "testapp/pkg/infra"

//import _ "testapp/pkg/services/a-service"
//import _ "testapp/pkg/services/b-service"
//import _ "testapp/pkg/services/c-service"

func main() {

	cliApp := new(cli.App)
	cliApp.Name = "your-app-name"
	cliApp.Usage = "summary of your app"
	cliApp.Version = "v1.0.0"

	cliApp.Flags = []cli.Flag{
		&cli.StringFlag{
			Name:    "profile",
			Usage:   "launch app with application-${profile}.yaml",
			EnvVars: []string{"SPRING_PROFILE"},
		},
		&cli.StringSliceFlag{
			Name:    "config",
			Usage:   "config directory",
			EnvVars: []string{"SPRING_CONFIG"},
			Value:   cli.NewStringSlice("config"),
		},
		&cli.StringSliceFlag{
			Name:    "property",
			Aliases: []string{"D"},
			Usage:   "set a spring property value",
		},
	}

	cliApp.Action = func(c *cli.Context) error {
		gs.Property("spring.config.locations", strings.Join(c.StringSlice("config"), ","))
		if profile := c.String("profile"); profile != "" {
			gs.Property("spring.config.profiles", profile)
		}
		for _, prop := range c.StringSlice("property") {
			if k, v, ok := strings.Cut(prop, "="); ok {
				gs.Property(k, v)
			} else if prop != "" {
				gs.Property(prop, "true")
			}
		}
		return gs.RunContext(c.Context)
	}

	if err := cliApp.Run(os.Args); nil != err {
		panic(err)
	}
}
```

### License

`Go-Spring` is released under version 2.0 of the Apache License.
