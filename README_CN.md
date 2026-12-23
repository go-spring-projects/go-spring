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

`Go-Spring` 的愿景是为 Go 程序员提供类似于 Java `Spring` 的强大 IoC 与配置框架，致力于提供简单、安全、可靠的开发体验。

本项目初始代码基于 [lvan100](https://github.com/lvan100) 创建的 [go-spring/go-spring](https://github.com/go-spring/go-spring)。

[English](README.md) | 中文

### 安装

需要 **Go 1.23+**：

```bash
go get go-spring.dev/spring@latest
```

### 主要特性
* **IoC 容器**：基于反射实现的控制反转（IoC）容器，支持结构体指针、接口、函数与 channel 作为 Bean，提供标签自动注入（`autowire` / `inject`）、构造函数注入（`Provide`）、配置类扫描（`Configuration`）以及类似 Go panic 栈帧的清晰装配报错。
* **灵活的配置管理**：受 Spring `@Value` 启发，支持从 YAML、TOML、Java `.properties`、代码 `Property()`、`GS_*` 环境变量和 `-D` 命令行参数按 5 层优先级加载配置，并绑定到基本类型、切片、Map 和嵌套结构体。
* **属性校验器**：内置基于 [expr-lang/expr](https://github.com/expr-lang/expr) 的 `expr` 标签校验器，同时支持通过 `conf.Register` 注册自定义校验器，以及通过 `conf.ValidateStruct` 递归校验结构体。
* **结构化日志（`log/slog`）**：内置基于标准库 `log/slog` 的具名日志注入（`logger:""`），支持全局注册和按 `App` 实例隔离。
* **动态属性刷新**：提供并发安全、支持事务回滚的运行时属性热更新（`dync`），覆盖基础类型、`dync.Array[T]`、`dync.Map[K, V]` 以及泛型 `dync.Value[T]`。
* **依赖序生命周期**：按 Bean 依赖顺序触发 `OnInit` / `OnAppStart`，关闭时按反序触发 `OnAppStop` / `OnDestroy`，初始化中途失败自动反序回滚销毁已初始化 Bean，并支持容器托管协程（`gs.Go`）。

### IoC 容器

在 Go-Spring 中，**结构体指针（`*T`）、接口、函数和 channel** 都可以作为 Bean 注册到 IoC 容器中；由 Bean 组成的切片和 Map 可作为集合自动注入的接收类型。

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
| `@ConditionalOnClass`                 | 不需要                    |
| `@ConditionalOnMissingClass`          | 不需要                    |
| `@Lookup`                             | ——                       |

### 快速开始

> Go 不支持运行时注解，需要通过代码显式注册 Bean（通常在 `init()` 或 `gs.Module` 中完成）。为了避免未引用的包被编译器裁剪，请使用匿名导入（`import _ "..."`）引入包含注册逻辑的包。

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
	// 注册对象 Bean
	gs.Object(new(MyApp))

	// 启动应用（阻塞直到收到 SIGINT/SIGTERM 或调用 gs.Shutdown）
	if err := gs.Run(); err != nil {
		panic(err)
	}
}

// Output:
// time=2026-01-01T12:00:00.000+08:00 level=INFO source=main.go:15 msg="Hello world" logger=go-spring
```

#### Bean 注册

Go-Spring 提供三种注册方式，均返回 `*gs.BeanDefinition`，可链式配置 `.Name(...)`、`.Primary()`、`.Order(...)`、`.Export(...)`、`.Init(...)`、`.Destroy(...)`、`.DependsOn(...)` 和 `.On(...)`：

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
	// 1. 注册对象 Bean
	gs.Object(&Foo{}).Name("default-foo")

	// 2. 注册构造函数 Bean（支持 arg.Value、arg.Option、"${prop}" 等参数绑定）
	gs.Provide(func(foo *Foo) *Bar { return &Bar{Foo: foo} }).
		On(cond.OnProfile("dev"))

	// 3. 注册配置类：自动扫描所有以 New 开头的导出方法
	// 注意：所有 New* 方法必须返回 (bean)、(bean, error)、(*BeanDefinition)
	// 或 (*BeanDefinition, error)，无法识别的签名会直接 panic 提示误用。
	gs.Configuration(new(MyConfiguration))
}
```

> 提示：如果需要在容器 `Refresh` 之后动态调用 `Get` / `Wire` / `Invoke`，请在任意 Bean 中通过 `` `autowire:""` `` 注入 `gs.Context`；否则容器在启动完成后会自动清理临时装配元数据以节省内存。

#### 独立 `App` 与开箱即用的 `gs.Run`

* **全局启动入口（`gs.Run` / `gs.RunContext`）**：开箱即用的阻塞式入口，内置 `SIGINT`/`SIGTERM` 信号处理（第二次收到信号立即恢复操作系统默认终止行为），配合 `gs.Ready()`、`gs.Shutdown(...)`、`gs.Properties()` 和 `gs.Use(...)` 使用。
* **独立非阻塞 `*gs.App`（`gs.NewApp`）**：配置、容器、日志完全实例隔离，适合单元测试、多运行时或自行编排生命周期的场景：

```go
app := gs.NewApp(
	gs.WithoutSystemEnv(),
	gs.WithoutCmdArgs(),
	gs.WithoutBanner(),
	// 可选：gs.WithResourceLocator(...), gs.WithEnv(...), gs.WithArgs(...),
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

#### 标签语法

属性绑定和依赖注入通过结构体字段标签声明。

##### 属性绑定

将配置属性绑定到基础类型、Map、切片和嵌套结构体。`value` 标签格式为 `` `value:"${key:=default}"` ``，其中 `key` 为属性名，`default` 为可选默认值。

![binding](binding.svg)

##### 依赖注入

通过 `autowire`（或 `inject`）标签按类型、名称或集合选择器注入依赖，支持可选注入（`?`）、延迟注入（`,lazy`）和有序集合注入（`a,*,b`）。

![autowire](autowire.svg)

### 条件注册

通过 `go-spring.dev/spring/gs/cond` 在注册时声明条件，按环境或依赖决定 Bean 是否生效：

```go
cond.OnBean(selector)                                 // 存在匹配 Bean 时生效
cond.OnMissingBean(selector)                          // 不存在匹配 Bean 时生效
cond.OnSingleBean(selector)                           // 仅存在唯一匹配 Bean 时生效
cond.OnProperty(name, options...)                     // 可选项：cond.HavingValue(v)、cond.MatchIfMissing()
cond.OnMissingProperty(name)                          // 属性不存在时生效
cond.OnProfile(profile)                               // 支持 spring.config.profiles 逗号分隔多 profile（如 dev,local）
cond.OnExpression(expression)                         // 基于 expr-lang/expr，内置函数：has(k)、prop(k, def...)、val(k, def...)、hasBean(sel)
cond.OnMatches(func(ctx cond.Context) (bool, error))  // 自定义条件函数
```

支持通过 `cond.Not(c)`、`cond.Group(op, ...)` 以及链式 `.And()` / `.Or()` 组合条件：

```go
// 常见基础条件：属性存在、环境 + 属性值组合
gs.Provide(NewRedisClient).On(cond.OnProperty("redis.addr"))
gs.Provide(NewCache).On(
	cond.OnProfile("prod").And().
		OnProperty("cache.enabled", cond.HavingValue("true")),
)

// 兜底默认实现：仅在未注册自定义实现时生效
gs.Provide(NewDefaultCache).On(cond.OnMissingBean((*Cache)(nil)))
```

当条件涉及**数值范围比较、枚举集合（`in`）、字符串前缀/后缀匹配（`startsWith`/`endsWith`）或“属性 + Bean”混合联动**时，推荐使用 `cond.OnExpression`（基于 `expr-lang/expr`）：

- `has(key)`：属性是否存在
- `prop(key, def...)`：取原始字符串值（支持缺省值）
- `val(key, def...)`：自动解析为 `bool` / `int64` / `uint64` / `float64` / `string`（`"0"`/`"1"` 保持整数）
- `hasBean(selector)`：容器内是否存在匹配 Bean（按名写 `"myBean"`，按类型写 `"pkg/path/pkg.Type:"`）

```go
// 1. 多参数数值阈值判断
gs.Provide(NewLocalCache).On(
	cond.OnExpression(`val("cache.max-items", "0") > 0 && val("cache.ttl-seconds", "0") >= 10`),
)

// 2. 枚举集合 / 环境过滤
gs.Provide(NewAuditInterceptor).On(
	cond.OnExpression(`prop("spring.config.profiles") in ["prod", "staging"] && val("audit.enabled", "true")`),
)

// 3. 按 DSN 前缀或服务名后缀切换实现
gs.Provide(NewPostgresDB).On(cond.OnExpression(`prop("db.dsn") startsWith "postgres://"`))
gs.Provide(NewMySQLDB).On(cond.OnExpression(`prop("db.dsn") startsWith "mysql://"`))

// 4. 多选一依赖源 & 属性 + Bean 联动
gs.Provide(NewDistributedLock).On(
	cond.OnExpression(`has("redis.endpoints") || has("etcd.endpoints")`),
)
gs.Provide(NewMetrics).On(
	cond.OnExpression(`val("metrics.port", "0") > 0 && hasBean("net/http/http.Server:")`),
)
```

> 提示：启动时设置 `GS_SPRING_DEBUG=true`（或 `-D spring.debug=true`）可打印条件过滤诊断报告，直观查看每个 Bean 命中或被过滤的具体原因。

### 属性数据源

Go-Spring 默认从 `./config/` 加载 `.properties`、`.yaml`/`.yml`、`.toml`/`.tml` 文件，按以下 **5 层优先级** 合并配置（从低到高，后加载的覆盖先加载的）：

1. `./config/application.{properties|yaml|yml|toml|tml}`
2. `./config/application-{profile}.{properties|yaml|yml|toml|tml}`
3. 代码显式设置的 `app.Property(...)` / `gs.Property(...)`
4. 前缀为 `GS_` 的环境变量（自动转小写并将 `_` 转为 `.`，如 `GS_DB_HOST=127.0.0.1` -> `db.host=127.0.0.1`）
5. 命令行参数 `-D key=value`、`-Dkey=value` 或 `-D key`（无等号时默认值为 `"true"`）

#### 内置配置项

| 配置键                         | 默认值                                  | 说明                                                          |
|:-------------------------------|:----------------------------------------|:--------------------------------------------------------------|
| `spring.config.locations`      | `config/`                               | 逗号分隔的配置目录（可在第 3–5 层设置）                        |
| `spring.config.profiles`       | `""`                                    | 逗号分隔的激活 profile，如 `dev,local`（可在第 3–5 层设置）    |
| `spring.config.extensions`     | `.properties,.yaml,.yml,.toml,.tml`     | 支持加载的配置文件后缀                                         |
| `spring.config.banner`         | `true`                                  | 是否打印启动 Banner                                            |
| `spring.debug`                 | `false`                                 | 启动时打印条件过滤诊断报告（可通过 `GS_SPRING_DEBUG=true` 开启）|
| `spring.app.shutdown-timeout`  | `30s`                                   | `Stop(ctx)` 未带 deadline 时 `OnAppStop` 的默认优雅停机超时    |

> 说明：显式配置的空字符串（`""`）会优先覆盖默认值（`${key:=default}`）；YAML 中的 `null` 或缺省值则会回退到默认值。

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

可以使用以下 YAML 配置绑定上述结构体：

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

### 属性校验器

Go-Spring 内置 `expr` 标签校验器（表达式中用 `$` 指代当前字段值），同时支持通过 `conf.Register` 注册自定义校验器。校验既会在属性绑定时自动触发，也可直接调用 `conf.ValidateStruct(s)` 对结构体（含嵌套结构体、指针、切片/数组及 Map 中的结构体元素）进行递归校验。

```go
// 内置 expr 校验器（无需额外注册）：
type ServerOptions struct {
	Port int    `value:"${port:=8080}" expr:"$>=1024 && $<=65535"`
	Name string `value:"${name}" expr:"len($) > 0"`
}
```

也可以集成第三方校验库，例如 [go-validator/validator](https://github.com/go-validator/validator)：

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
	gs.Property("db.port", "0") // 触发校验失败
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

### 动态刷新属性

`dync` 提供并发安全、支持原子回滚的运行时属性热刷新（若任一字段绑定或校验失败，本次刷新自动整体回滚）。内置类型包括 `dync.Bool`、`dync.Int32`、`dync.Int64`、`dync.Uint32`、`dync.Uint64`、`dync.Float32`、`dync.Float64`、`dync.String`、`dync.Duration`、`dync.Time`、`dync.Array[T]`、`dync.Map[K, V]` 以及泛型 `dync.Value[T]`。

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

### 结构化日志

自动注入基于标准库 [log/slog](https://pkg.go.dev/log/slog) 的具名日志实例，既可以通过 `gs.SetLogger` 全局注册，也可以通过 `gs.WithLogger` / `app.SetLogger` 在单个 `App` 实例内隔离注册。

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

			// 写入日志文件
			if len(logger.File) > 0 {
				file, err := os.OpenFile(logger.File, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
				if nil != err {
					panic(err)
				}
				logWriter = file
			}

			// 同时输出到控制台
			if logger.Console {
				if logWriter != io.Discard {
					logWriter = io.MultiWriter(os.Stdout, logWriter)
				} else {
					logWriter = os.Stdout
				}
			}

			// 设置日志级别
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

			// 注册到 go-spring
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

### 依赖序生命周期与事件

Bean 可以实现生命周期接口（或通过 `.Init(...)` / `.Destroy(...)` 注册回调）：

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

执行顺序严格遵循依赖关系：
1. **启动阶段**：按依赖正序执行 `Init` / `OnInit` -> 按依赖正序触发 `OnAppStart`。若 `Refresh` 中途某个 Bean 初始化失败，已成功初始化的 Bean 会自动按反序销毁。
2. **关闭阶段**：按依赖反序触发 `OnAppStop`（调用方 `ctx` 无超时时自动套用 `spring.app.shutdown-timeout`）-> 取消并等待 `gs.Go` 启动的托管协程退出 -> 按依赖反序执行 `Destroy` / `OnDestroy`。

![order](event.svg)

### Web Starter

匿名导入 `_ "go-spring.dev/spring/web/starter"` 即可启用内置 HTTP 服务 Starter（基于 `go-spring.dev/web`）：配置 `http.addr` 后自动注册主 `web.Router` 与 `*web.Server`，将 `conf.ValidateStruct` 注册为 `web/binding` 校验器，并在 `OnAppStart` / `OnAppStop` 中启停服务。

```go
import _ "go-spring.dev/spring/web/starter"
```

### 项目布局

以下是中大型 `Go-Spring` 应用推荐的目录结构，便于在项目演进过程中保持清晰的模块边界，避免隐藏依赖和全局状态膨胀。

> 如果只是学习 Go 或编写小型工具，采用更简单的扁平目录即可。

```
|-- cmd                             # 应用主入口目录
|   |-- bizapp                      # 业务应用
|       `-- main.go                 # 启动入口
|-- config                          # 配置文件根目录
|   |-- application.yaml            # 默认配置
|   `-- application-dev.yaml        # 环境配置
|-- pkg                             # 可复用的业务与基础库
|   |-- internal                    # 内部私有代码
|   |-- api                         # 协议定义文件（如 .proto）
|   |-- common                      # 通用代码包
|   |-- infra                       # 基础设施包
|   |-- services                    # 业务服务实现目录
|       |-- a-service               # 服务 A
|       |-- b-service               # 服务 B
|       `-- c-service               # 服务 C
|-- docs                            # 设计与使用文档
|-- tools                           # 辅助工具（如 protoc）
|-- scripts                         # 构建、安装、分析脚本
`-- Makefile                        # Makefile
```

推荐的 `main.go` 写法：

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

`Go-Spring` 基于 Apache License 2.0 协议开源。
