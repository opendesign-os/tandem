# AGENTS.md

本仓库的规范，写代码和文档前先读。项目说明见 [README.md](README.md)，各层的详细设计在 [docs/layers/](docs/layers/)。

## 编码规范

- 语言：文档用中文；代码一律用英文，包括标识符、接口、参数、命令、日志、错误信息、接口返回的文字、契约里的说明和示例数据；界面文字按[国际化](#国际化)放进语言包，代码里的中文只出现在中文语言包里。
- 命名：用行业通用的英文单词，优先一个单词，语义清晰；一个单词说不清时再组合；不用缩写和生造词。
- 注释：不写，靠命名和结构表达意图，导出的符号也不写文档注释；只保留编译指令和生成代码自带的标记。
- 简单：职责清晰，高内聚低耦合；不重复，不过度抽象；参数通用、可扩展；先做最小的完整方案。
- 复用：优先用成熟的开源库，不自研同类功能。
- 接口：遵循 HTTP 和 OpenAPI 的通行做法，命名统一、语义清晰，兼顾兼容和扩展。
- 不留冗余：不加用不到的代码、配置、环境变量、字段和文档；不留空目录和占位文件；不为兼容旧代码或旧数据保留分支。
- 统一：同一个概念在代码、文案、接口和文档里用同一个词。

## 文档规范

- 分工：AGENTS.md 写规范和目录结构，即代码和文档怎么写、放在哪，各应用的代码结构也在这里；README.md 写说明；DEPLOY.md 只写部署步骤。根目录的 README.md 是总文档，写范围、架构、关键决策、调研结论和术语，跨层的内容都在这里；根目录的 DEPLOY.md 写部署和更新的操作步骤；架构每层一份，放在 `docs/layers/`，只写该层的设计；应用目录的 README.md 是使用说明，写这个应用的职责、依赖、配置和运行，代码结构不写（在 AGENTS.md），部署步骤不写，链到 DEPLOY.md。
- 文件名：文档除 README.md、AGENTS.md、DEPLOY.md 外一律用中文。层文档与一级标题一致，如 `docs/layers/数据层.md`；图片与引用处的图题一致，如 `docs/images/总体架构.svg`。
- 图只放 SVG，统一放在 `docs/images/`：体积小、可以直接改文字、能看 diff。需要 PNG（PPT、聊天）时从 SVG 临时导出，不入库，例如 `msedge --headless=new --force-device-scale-factor=2 --window-size=<宽>,<高> --screenshot=out.png file:///…/docs/images/总体架构.svg`。
- 图片用 `<img src="…" alt="图题">` 引用，不用 `![图题](…)`：Markdown 图片语法会把路径里的中文编码成 `%E6…`，有的预览器不解码就找不到文件。
- 改变设计时先改总文档的关键决策，再同步对应的层文档。文档只写最终的架构与分层设计：不写实施计划和阶段，不保留被替换的内容和放弃的方案。
- 官方文档没写清楚、要实测的地方标【需实测】，实测后改写成结论。
- 涉及外部规范和第三方项目的结论注明版本或日期，如 MCP 2026-07-28、Langfuse 官方插件 v1.2.2、2026-11-30 查阅。

## 目录结构

```
tandem/
├── README.md               项目说明（总文档）
├── AGENTS.md               规范和目录结构（本文）
├── DEPLOY.md               部署步骤
├── docs/
│   ├── layers/             各层的详细设计
│   └── images/             插图，只放 SVG
├── apps/                   可独立部署的应用，一个目录一个
│   ├── web/                报表网站的界面：Vue 3 单页应用，见 web 的代码结构
│   └── api/                插件和外部应用的接口、转发到 Langfuse、网站接口、web 的静态文件、定时任务：Go，见 api
├── packages/               TypeScript 的共享包，见下表
├── libs/<语言>/            同一语言的服务之间共享的代码
├── plugins/                Claude Code 插件，一个目录一个
│   └── tandem-plugin/      fork 自 Langfuse 官方插件，Python 3.12 + uv
├── deploy/                 编排文件，如 compose、Kubernetes 清单
│   └── compose.yaml        本地一键启动：用 api 的 Dockerfile 构建，只绑定 127.0.0.1:39300
├── .claude-plugin/
│   └── marketplace.json    插件市场 mspbots，登记 plugins/ 下的插件；员工电脑经 claude.ai 的托管设置从这里安装
├── package.json            工作区脚本：dev、build、typecheck、generate
├── orval.config.ts         从服务契约生成 models、queries 的配置
├── pnpm-workspace.yaml
└── tsconfig.base.json      TypeScript 公共配置
```

- pnpm 工作区包括 `apps/*` 和 `packages/*`；`apps/api` 是 Go 模块，`plugins/` 下是 Python，都不属于 pnpm 工作区。
- 按需创建：没有内容就不建目录。
- 应用之间不引用彼此的代码，只依赖对方的接口契约。web 的写法见[路由约定](#路由约定)和[web 的代码结构](#web-的代码结构)，服务的结构见[服务目录结构](#服务目录结构)，api 的见 [api](#api)。

`packages/` 下一个目录一个包，包名是 `@<仓库>/<目录名>`，一个包一种功能：

| 包 | 内容 | 依赖的包 |
|---|---|---|
| models | 数据模型校验层：从服务契约生成的类型和 zod 模型，和服务的 `models` 是同一份数据模型；另有契约之外手写的模型，如路由的 search 参数 | — |
| queries | 查询层：从服务契约按 tag 分文件生成的请求函数（一个接口一个）和 TanStack Vue Query 的查询、变更、查询键；另有手写的 QueryClient 配置、接口错误和失效工具 | models |
| common | 与框架无关的工具，如按当前权限判断、单元 slug 路径的覆盖、日期、文件下载、版本比较 | models |
| i18n | 语言包（中文、英文）和数字、日期格式 | — |
| composables | Vue 组合式函数，如按当前权限判断、复制、语言、选项、加载和空状态的提示 | models、queries、common、i18n |
| shadcn | shadcn-vue 生成的基础组件和主题 | — |
| components | 业务组件：页面骨架、图表、筛选、表格和分页、确认对话框、成员头像和徽标、数据展示 | models、shadcn |

- 包的代码直接放在包目录下，不建 `src/`；入口是包根目录的 `index.ts`。包直接导出 TypeScript 源码，不单独构建。
- 集中导出：每一级目录都有 `index.ts`，导出这一级的文件和子目录，上一级再导出它；目录外从目录导入，不深入到目录里的文件。子目录之间会重名时（如各服务生成的代码），上一级用 `export * as <子目录> from './<子目录>'`。生成的目录以生成器的输出为准。
- `package.json` 的 `exports` 导出 `.`，按服务生成的目录再单独导出 `./<服务>`；`shadcn` 按 `components.json` 的约定一个组件一个目录，另外导出 `./components/*` 和 `./theme.css`。
- 生成：`models`、`queries` 里按服务分的目录由 Orval 从各服务的 `docs/openapi.json` 生成，配置在根目录的 `orval.config.ts`，每个服务一项：`models/<服务>` 放 zod 模型和由它推出的同名类型（`schemas.type: 'zod'`）；`queries/<服务>` 放用 fetch 的请求函数和 TanStack Vue Query 的代码（`client: 'vue-query'`），用 `schemas.importPath` 按包名引用 `models`。请求失败时抛出带 `status` 和 `info`（错误响应体）的 Error，成功时直接返回数据（`override.fetch` 的 `forceSuccessResponse: true`、`includeHttpResponseReturnType: false`）。契约变了就在根目录运行 `pnpm generate`；生成的目录提交、不手改，也不放手写的文件。
- 依赖只沿上表的方向，不反向、不循环；应用按需依赖包。
- 应用的 `src/` 下的目录同样集中导出；`routes/` 里的路由文件例外，因为文件路由里每个文件都是路由，其中的 `-components/` 照常集中导出。

## 服务目录结构

`apps/` 下的 Go 和 Python 服务都按下面的结构组织，两种语言的层和名字相同：

```
<服务>/
├── <代码>/
│   ├── api/             路由、处理函数、中间件
│   ├── models/          数据模型校验层：接口的请求、响应和校验规则
│   ├── services/        应用服务
│   ├── domain/          领域类型和规则，不做 I/O
│   ├── schemas/         表：一张表一个类型
│   ├── repositories/    读写服务自己的数据
│   ├── clients/         调用别人的系统
│   ├── tasks/           后台任务和定时任务
│   └── app/             读配置、组装各层、启动和关闭
├── migrations/          表结构的变更历史
├── queries/             Go：sqlc 的查询 SQL
├── tests/               Python：测试
├── docs/openapi.json    接口契约，从代码生成后提交
└── README.md            职责、依赖、配置和运行
```

- `<代码>`：Go 是 `internal/`，入口 `main.go` 放在服务根目录；Python 是 `src/<服务>/`，包名就是服务名，入口是包里的 `main.py`，在 `pyproject.toml` 的 `[project.scripts]` 里登记成命令。
- 入口提供命令行：`serve` 启动服务，`openapi` 输出接口契约，其余是服务自己的命令。
- 构建文件放在服务根目录：Go 是 `go.mod`、`sqlc.yaml`、`.golangci.yml`、`Dockerfile`，Python 是 `pyproject.toml`、Alembic 的配置、`Dockerfile`。

| 目录 | 放什么 | Go / Python |
|---|---|---|
| `api` | `routes` 文件集中登记路由：方法、路径、operationId、tag、摘要、错误码；处理函数按资源分文件，只取参数、调服务、写响应；中间件；当前调用方等请求级依赖 | huma，用 humago 接标准库的 `ServeMux` / FastAPI |
| `models` | 数据模型校验层：接口的请求、响应和校验规则；契约里的数据结构从这里生成 | 结构体加 `json`、`doc`、`enum`、`minimum` 等标签 / Pydantic，`extra="forbid"` |
| `services` | 应用服务，一个用例一个方法，参数用结构体，不堆位置参数；收发 `models` 的类型，负责和 `schemas` 互相转换 | — |
| `domain` | 实体、值对象、跨对象的规则、领域事件，以及领域需要、由 `repositories` 或 `clients` 实现的接口；不做 I/O | — |
| `schemas` | 表对应的结构，一张表一个类型 | sqlc 从 `migrations` 生成，开 `emit_db_tags` / SQLAlchemy 2 声明式 |
| `repositories` | 服务自己的数据（数据库、向量库、对象存储）：查询、写入、事务、加锁；收发 `schemas` 的类型 | 调用 sqlc 生成的查询；可选的筛选条件也写在查询里，如 `(@tag = '' OR …)`，由参数决定是否生效 / SQLAlchemy 会话 |
| `clients` | 别人的系统：其他服务、模型、第三方 API、git、身份提供方；一个系统一个文件 | — |
| `tasks` | 后台任务、定时任务、队列；只调用 `services` | River / 按需选择 |
| `app` | 读配置、组装各层、创建 HTTP 服务、启动和关闭；只被入口和测试引用 | — |

- 依赖方向：`api`、`tasks` → `services` → `repositories`、`clients`；`repositories` → `schemas`。`models` 只在 `api`、`services` 里用，`schemas` 只在 `services`、`repositories` 里用：表结构不出现在接口层，接口结构不出现在数据层。`domain` 不依赖任何层，各层都可以引用它；`models`、`schemas` 除 `domain` 外不引用其他层。
- 表只手写一份：Go 手写 `migrations/` 和 `queries/` 里的 SQL，用 `sqlc generate` 生成 `schemas`；Python 手写 `schemas`，用 Alembic 自动生成迁移，检查后提交。迁移只向前，随服务发布，启动时加锁执行。
- 契约只手写一份：`openapi` 命令从 `models` 和路由登记生成 `docs/openapi.json`，前端的 `models`、`queries` 再从它生成，见[目录结构](#目录结构)。前后端的 `models` 是同一份数据模型；服务的 `schemas` 是表，只在服务内部用，不进契约。
- 生成的代码和契约都提交、不手改，CI 检查是否最新：`sqlc diff`、`alembic check`，重新生成契约和前端的两个包后 `git diff --exit-code`。
- 命名：目录名就是包名，用一个小写英文单词；层内按资源分文件，文件名用复数，与表名、路径一致，如 `skills.go`、`skills.py`；一层太大时按功能分子目录。`models`、`schemas` 里的类型名在服务内唯一。不建 `utils`、`core` 这类看不出内容的目录，放不进某一层的代码放进用它的那一层。
- 导出：Python 每个层目录的 `__init__.py` 导出这一层对外的名字，别的层从层目录导入，如 `from <服务>.models import Skill`；服务的顶层包不汇总导出各层，避免循环导入。Go 的包就是目录，不做汇总导出。
- 配置集中在一处：配置文件或环境变量二选一，由 `app` 读取；沿用通行的和各库约定的环境变量，如 `DATABASE_URL`、`OPENAI_API_KEY`、`AWS_*`，不另造同义的变量。
- 测试：Go 的测试和代码放在一起（`_test.go`）；Python 的测试放 `tests/`，按层组织。数据库测试用环境变量指定测试库，没设置就跳过；每个测试在事务里跑，结束时回滚。

### api

`apps/api` 是 Go 服务，按上面的结构组织：

```
main.go               命令行：serve、openapi、health、keys、tasks
internal/
├── api/              huma 登记的接口（routes.go）和处理函数（按资源分文件，和 operationId 同名）；错误格式；请求 ID、访问日志、请求体上限、gzip 请求体、客户端 IP；会话 cookie、API key 和个人令牌的校验（插件的配置和事件接口另认带 `tandem.events.write` 的组织级 key，按请求头里的 claude.ai 账号找到令牌）、限流、系统管理员密码和设备授权用户码的防爆破；插件授权（devices.go：表单格式的请求、RFC 6749 的错误；签发授权码的网站接口）；统计事件的逐条字段校验；列表接口（lists.go：按查询结构体给契约补可排序、筛选、分面和搜索字段的说明，`format=csv` 时写 CSV）；SCIM 接口（scim.go：在 elimity-com/scim 上实现 User 和 Group 的资源处理，SCIM 属性和成员、用户组之间的映射，过滤只接受 eq 和 and，attributes 和 excludedAttributes）；/lf/* 转发（gateway.go：给 span 盖上成员和组织的身份，去掉插件传来的同名字段，按上报排除去掉命中会话的 span）；web 的静态文件
├── models/           接口的请求、响应和校验规则；列表接口的查询结构体（一处声明可排序、可筛选、分面和搜索的字段）和分页响应
├── services/         应用服务：OIDC 登录、系统管理员登录、会话、进入组织和模拟成员、组织、一次性登录链接；组织与权限（iam.go 里的 can 和 scope，系统管理员模拟时另有注册表 Impersonation 里的权限；单元、成员的编辑、外部应用写入和 CSV 导入、用户组、项目和规则、重新归属、角色、授权和授出的限制、开关的取值、API key、SCIM 同步的读写规则、组织的审计和系统审计）；插件授权（authorizations.go 是授权码，devices.go 是设备授权和换令牌）、令牌、删除组织的数据、入库、上报排除（exclusions.go：系统管理员增删排除项，按成员解析，转发对话时找出命中的会话）、费用、报表和导出、周报分享、删除申请、沉默检测、清理、读取对话和删除会话（conversations.go）、健康检查；列表的分页、筛选、排序、搜索、分面和导出审计（lists.go）
├── domain/           注册表（registry.go 是类型，iam.go 是通用的 iam、system 声明，tandem.go 是 Tandem 的声明）、范围和节点的写法、覆盖和锚点、单元树、开关的类型校验和取值链、标签的筛选和归属规则的校验；登录的尝试和 ID token 的邮箱规则、会话（系统管理员标记）、API key、令牌、设备码和用户码的格式、设备授权的轮询规则、授权码的回环地址和 PKCE 校验、User-Agent 里的版本、事件的时间窗口、报表的周期、上一周期、趋势、分段、移动平均和名单规则、沉默规则、保留期、模型价格的匹配和计价（prices.go）、上报排除的选择器校验、按邮箱解析和模式匹配（exclusions.go）、列表游标的编码和校验（cursors.go）、错误，以及由 clients 实现的接口
├── schemas/          sqlc 从迁移和查询生成的代码
├── repositories/     连接统计库、执行迁移、事务、健康检查、定时任务用的 advisory lock
├── clients/          Langfuse（API key 认证、观测的游标分页、删除 trace、模型价格表的分页、健康检查）和身份提供方（OIDC 发现、授权码加 PKCE 的换取、ID token 的签名和 nonce 校验）
├── tasks/            定时任务的时间表（robfig/cron v3），任务本身在 services
└── app/              读取和校验全部环境变量（config.go），组装各层，启动和优雅退出
migrations/           goose 的 SQL 迁移，编进二进制
queries/              sqlc 的查询
docs/openapi.json     接口契约，由 openapi 命令生成
```

- 契约：每个接口都在 `api/routes.go` 登记，带 tag 和安全方案：`session`（会话 cookie）、`key`（API key，带所需的权限）、`token`（插件的个人令牌）。外部应用接口的 tag 是 `applications`，插件接口的 tag 是 `plugin`，网站接口按资源分 tag；web 的代码生成排除这两个 tag 和跳转类的接口（health、login、callback、link）。SCIM 接口 `/scim/v2/*` 由 elimity-com/scim 提供，自带 `/ServiceProviderConfig`、`/ResourceTypes`、`/Schemas` 发现接口，不在契约里。`POST /v1/events` 关掉了 huma 的整体校验，由处理函数按契约里的 TurnEvent、SessionEvent 逐条校验，不合法的放进 rejected；请求体除了 events 不能有别的字段，用原始请求体检查。
- 定时任务：`internal/tasks` 用 robfig/cron v3 在 `serve` 的进程里按本地时区触发，任务本身是 services 的 `Cleanup`、`DetectSilence`、`Reattribute`、`RefreshPrices`，取锁用 repositories 的 `Exclusive`（`pg_try_advisory_lock`）；`RefreshPrices` 启动时先执行一次，取价格表不取锁，放在进程内存里，补费用时取锁。任务和时间表见[服务层.md](docs/layers/服务层.md#定时任务tasks)。
- 镜像：`Dockerfile` 以仓库根目录为构建上下文，排除规则在 `Dockerfile.dockerignore`；分三步构建：先用 Node 和 `package.json` 里 packageManager 指定的 pnpm 构建 web，再编译 api，最后把 api 和 web 的构建产物（放在 `/web`）装进 distroless 镜像，`HEALTHCHECK` 执行 `/api health`。
- ltree：单元路径是 ltree，sqlc 把它映射成 Go 的 string；查询里传路径数组写 `sqlc.arg(paths)::text[]::ltree[]`，读路径时直接选列，不要转成 text，否则 sqlc 认不出可空。

## 路由约定

web 用 TanStack Router 的文件路由（`@tanstack/router-plugin`，`target: 'vue'`，`autoCodeSplitting`），写法和 `src/` 的结构参照 TanStack Router 仓库的官方示例（examples/vue、examples/react，2026-12-02 查阅）：

- `src/` 的结构：`main.ts` 创建应用、装插件并挂载；`router.ts` 创建路由，注册路由和 `staticData` 的类型；`routes/` 下的文件就是路由，`routeTree.gen.ts` 由插件生成、不手改；`components/` 放跨路由的应用组件；`composables/` 放组合式函数（React 示例里的 `hooks/`）；`utils/` 放数据和辅助函数，如示例数据、显示规则、请求；`styles.css` 是样式入口。
- 一个路由两个文件：`<路由>.ts` 用 `createFileRoute` 声明 search 校验、`beforeLoad` 和 `staticData`；`<路由>.component.vue` 是页面组件，插件按路由自动分包。
- `__root` 是根路由：界面语言、通知、404；`_shell` 是无路径的布局路由：区域栏、导航、顶栏、命令面板。
- 页面在 `staticData` 里声明所属的区域和页面，菜单、面包屑和浏览器标题都从这里取；路径按区域分目录时，区域写在该目录的 `route.ts`。菜单定义在 `_shell/-components/menu.ts`，链接用 `linkOptions` 声明，保留类型检查。
- 没有自己内容的索引路由，在 `beforeLoad` 里抛出 `redirect`。
- 只给某个路由用的组件放在同级的 `-components/`（以 `-` 开头的目录不生成路由）；跨区域的应用组件放 `src/components/`；能在别处复用的放 `packages/components`。
- search 参数用 `packages/models` 里手写的 zod 模型校验，字段写成 `.default(x).catch(x)`：链接里可以省略，非法值回落到默认值；路由加 `stripSearchParams`，默认值不出现在地址栏。页面用 `getRouteApi(<路由 ID>)` 的 `useSearch()` 读取、`useNavigate()` 修改。

## web 的代码结构

`apps/web` 按[路由约定](#路由约定)组织：

```
index.html
vite.config.ts               插件：Tailwind、TanStack Router（文件路由、自动分包）、Vue；生成的 zod 模型按纯函数做摇树；开发服务器把 /api 代理到 api
src/
├── main.ts                  创建应用：i18n、QueryClient（接口错误按错误码提示，401 回登录页）、路由上下文，挂载
├── router.ts                创建路由，注册路由和 staticData 的类型（区域、页面、所需权限）
├── styles.css               Tailwind、主题、全局滚动条（细、悬停时显示）
├── routeTree.gen.ts         路由树，由 TanStack Router 插件生成
├── components/              跨区域的应用组件：Logo、时间范围 Range、个人报表 Usage 和最近会话 Sessions（能看对话时点一条在抽屉里打开，能删除会话时每条带删除按钮）、令牌状态 TokenState、插件状态 Status、
│                            API key 列表 Keys（按级别取接口，自己分页）和新建 KeyDialog、审计列表 Audits（组织审计和系统审计共用，自己分页）、
│                            范围选择 ScopePicker（组织、单元、项目、汇报线）、本人才能做的操作 Personal（模拟成员时置灰并说明原因）、
│                            系统管理员选择要模拟的成员 ImpersonateDialog、条件编辑 Selector（排除项和归属规则共用：一行一个“字段 = 模式”，已选的字段不再出现在其他行）、
│                            新建和修改项目 ProjectDialog（管理后台和按项目报表共用，新建时可以预填字段和规则）、
│                            对话抽屉 Transcript、每一轮 Exchange（进入可视范围再渲染）和思考过程 Thinking（对话页面、会话详情和最近会话共用）
├── composables/             useGlossary（权限、预置角色、开关、标签的显示名和条件的写法，只查语言包、不发请求）、
│                            useRegistry（注册表、角色和开关的定义，带上 useGlossary，另有自定义角色的名称和开关取值的写法）、useNames（单元、项目、范围的显示名和路径）、
│                            usePage（页面标题）、useSignOut（退出登录）、useOrganization（进入、切换、离开组织）、
│                            useImpersonation（打开成员选择）、useIdentity（当前身份的姓名、邮箱、首字母，是否正在模拟）、
│                            useFigures（指标的名称、口径、格式、变化和走势线）、useModels（模型的颜色、堆叠面积和费用排行）、useEfforts（按模型和档位的 effort 轮数、token 和估算费用）、useSources（按运行位置和入口的轮数、token 和估算费用）、
│                            useHours（星期 × 钟点热力图的数据和标签）、useDays（时间范围里每天的标题）、
│                            usePlugin（本人的令牌、插件的上报状态、版本是否低于最低版本）、useTranscript（对话的读取、搜索和标题，抽屉和会话详情共用）、
│                            useCompare（较上期：上一期为 0 显示“新增”，上一期远小于本期或计数不到 5 时显示绝对增量，否则显示百分比）
├── utils/                   session（路由守卫取 /api/me，其中带着权限，401 时去登录页；没开放 OIDC 时 /authorize 和 /device 改为显示未开放成员登录）、permits（页面所需区域和权限的判断）、
│                            branches（单元树的下拉选项）、zones（时区选项）、counted（指标条分段写上数值，段数超过上限时只留前几段，其余合并成“其他”）、
│                            conversation 和 thinking（读取对话和思考过程的查询选项：每次读取都记入审计，取到后不再重新请求）、complete 和 trimmed（条件是否填完整、去掉模式的首尾空白）
└── routes/
    ├── __root.*             根路由：浏览器标题、通知、开发工具、界面语言、出错页、404
    ├── login.*              登录：开放 OIDC 时的“用 OIDC 登录”按钮、系统管理员的密码表单、登录失败的原因
    ├── organizations.*      成员属于多个组织时选一个进入
    ├── pending.*            未开通
    ├── _shell.*             应用外壳：取 /api/me，没登录、未开通、没选组织、无权访问时跳转；区域栏、菜单、顶栏、命令面板；
    │                        系统管理员模拟成员时的横幅（切换成员、停止模拟）和成员选择对话框
    └── _shell/
        ├── -components/     外壳组件：Rail（区域、通知）、Navigation（菜单、数量、插件状态）、Topbar（组织切换、账号菜单）、Palette；
        │                    菜单定义和按权限过滤 menu.ts，通知来源 notices.ts（未读周报、当天新的沉默、待处理的删除申请）
        ├── index.ts         根路径：在组织里跳到 /me，不在组织里的系统管理员跳到 /system，成员跳到组织选择
        ├── me/              我的：报表、插件（上报状态、绑定步骤、令牌、上传说明、删除申请）、API key、周报（收到的、我分享的）；
        │                    -components 里是绑定步骤 Binding（没绑定时在页面上，已绑定时在对话框里；命令带上本站的地址）
        ├── org/             管理层：总览、按成员、个人只读报表、按单元（逐级查看）、按项目（费用、预算和未归属的用量）、名单，都按地址里的范围和项目筛选；
        │                    -components 里是范围选择 Scope、项目筛选 Project、导出 Export、未归属的用量 Unattributed（按仓库或文件夹分行，每行可以建成项目）
        ├── admin/           管理后台：单元树和详情、项目和详情、成员（编辑、导入）、用户组、角色和权限矩阵、授权、开关、审计、
        │                    API key、SCIM、令牌、删除申请、对话、沉默名单；-components 里是各页的对话框、授权列表 Bindings、
        │                    权限矩阵 Matrix、按注册表生成的开关表单 Settings 和输入 SettingField、授权主体 Principal 和 PrincipalPicker；
        │                    units/-components 里是详情的操作和五个标签页（成员、授权、开关、下级、项目）以及按单元汇总用量的 rollup；
        │                    projects/-components 里是归属规则 Rules
        └── system/          系统：组织（进入时选择要模拟的成员，新建时可以填第一位组织管理员）、API key、价格、上报排除（新增排除项的对话框 ExclusionDialog）、系统审计
```

- 页面：在 `staticData` 里声明区域（`area`）和所需权限（`access`，注册表里的权限，可以带锚点范围）；外壳按 `GET /api/me` 里的权限过滤菜单，规则见[展示层.md](docs/layers/展示层.md#导航)。
- 请求：页面只用 `@tandem/queries/api` 里生成的 TanStack Vue Query 钩子和请求函数，参数和返回值的类型、表单的校验规则都取 `@tandem/models/api` 里生成的 zod 模型；路由的 search 参数是 `@tandem/models` 里手写的 zod 模型，枚举和默认值取自生成的参数模型。
- 路径参数：生成的请求函数不编码路径参数，单元的 slug 路径和会话 ID 由调用方用 `encodeURIComponent` 编码（api 要求 `/` 写成 `%2F`）。
- 权限：菜单和按钮按 `/api/me` 里的权限近似判断（`@tandem/common` 的 `holds`：组织范围覆盖一切，单元范围覆盖子树），只为了不显示用不了的东西，结果以 api 为准。
- 缓存：查询 30 秒内不重新请求；任何修改成功后让全部查询失效，页面上的数据随之刷新；切换组织或被模拟的成员后清空缓存，按新的权限重新判断当前页面。对话和思考过程每次读取都记入审计，取到后不再因为切回窗口而重新请求。查询第一次失败时提示写在页面上，已有数据时刷新失败才弹出提示；修改失败一律弹出提示，登录表单这类自己显示错误的除外。
- 范围：管理层页面的 `?scope=` 为空时请求不带这个参数，由 api 取默认的范围，选择框显示返回的范围。
- 导出：列表接口加 `format=csv` 就是导出，按当前的筛选、排序和搜索返回全部行；网页用生成的 `getXxxUrl(params)` 拼地址直接下载，文件名和 BOM 由 api 给。报表类接口（`/api/org/*`、会话列表）要 `tandem.reports.export`，没有这个权限不显示导出按钮。
- 分页：列表接口返回 `{items, next_cursor, total, facets}`，`@tandem/composables` 的 `useCollection` 按游标每次取 50 条，筛选、排序或搜索变了就从第一页重来。表格（components 的 DataTable）虚拟滚动、表头固定，滚到底自动取下一页；工具栏有分面筛选（带数量）、总数、搜索、管理列（存在 localStorage 的 `tandem.columns.<表>`）和导出。最近会话按游标翻页，每页的 `days` 合并后做按天分组的标题。不分页的小表（报表里算出来的行）在浏览器里排序。
- 分包：页面代码按路由分包，入口只含路由定义、search 参数的校验和 `/api/me` 的守卫。生成的请求代码按契约的 tag 分文件（`queries/api/<tag>.ts`，由 Orval 在同一目录生成的 `index.ts` 汇总导出），入口只带守卫用到的 `me`，其余打进用到它们的分包；生成的 zod 模型按纯函数摇树，入口里只有 search 参数用到的几个。图表、较重的对话框和抽屉是异步组件，用到时才加载；其余模块交给 Rolldown 的默认分包，不手工分组。路由的 loader 和列表的辅助函数只从不含组件的目录（如 `utils`）导入，免得把组件带进入口。
- 列表：`useCollection({ fetch, key, url, params, sort, limit, exportable })`，类型只从 `fetch` 推断，如 `useCollection({ fetch: listOrgMembers, key: getListOrgMembersQueryKey, url: getListOrgMembersUrl, params: () => ({ scope, range }), sort: [{ id: 'turns', desc: true }] })`；带路径参数的接口把三个函数包一层，`fetch` 的参数写明类型。返回一个响应式对象：`sorting`、`filters`、`search`、`items`、`pages`（每页原始响应，取 `range`、`days` 等）、`total`、`facets`、`more`、`loading`、`stale`、`pending`、`error`、`next()`，以及 `download()`（`exportable` 为假时没有，比如缺 `tandem.reports.export`）。
- 表格：接口分页的表格写 `<DataTable :collection="list" :columns name>`，排序、分面、搜索、总数、加载更多和导出 CSV 都由这个对象驱动；本地数据写 `:data`，可以带 `sort`、`sortable`。列的 `meta.facet`（值的显示名）让这一列出现在分面下拉里，`meta.hidden` 默认隐藏，`meta.from`（`2xl` 到 `6xl`，即表格宽 42rem 到 72rem）声明表格多宽时才显示这一列，`meta.align`、`meta.muted`、`meta.class` 管对齐和颜色；被隐藏列的关键信息用 `@<宽度>/table:hidden` 并到前面一列的第二行。工具栏放不下时依次把管理列和导出收成图标、搜索收成图标按钮、分面收进“筛选”下拉，分面超过 3 个时一直收在“筛选”里；接口没声明排序的列写 `enableSorting: false`。页面的标签和筛选放 `#filters` 插槽，空状态放 `#empty` 插槽，有搜索或分面筛选和默认的不同时没有结果改为显示“没有符合条件的记录”；`selectable` 加 `identify` 开多选，批量操作放 `#bulk`。`name` 用来在浏览器里记住列的显隐。
- 指标格：Metric 和 Strip 收同样的字段：`label`、`value`、`hint`、`detail`（说明行）、`change`（较上期，用 useCompare 或 useFigures 算），图形只给一种：`trend`（带 `labels: [起, 止]`）、`ticks`、`quota`、`parts`；`ratio`、`gauge` 画在数字左边。Strip 按位置取色，并让同一条的图形区和标注行等高。
- 卡片：Panel 有 `title`、`description`、`loading`、`message`（空或出错时的文字）、`lazy`（进入所在滚动区域的可视范围前 200px 才渲染，滚动区域是带 `data-scroll-restoration-id` 的主内容区或抽屉）、`flush`（表格贴边）和 `#actions`、`#footer` 插槽；底部汇总用 Summary（`items: {label, value, change?}[]`）。同一排的卡片放在 grid 里自然拉伸，不写 `items-start`。
- 排行：Bars 的每项是 `{label, value, detail, change}`，胶囊底条按数值比例，`columns: 2` 两列排，`icon` 和 `#actions` 给每行加图标和按钮。
- shadcn-vue 的组件：用它的命令行加到 `packages/shadcn`（在那个目录运行 `pnpm dlx shadcn-vue@2.9.0 add <组件>`，已有的文件不覆盖）。生成后改过的地方：主题 `theme.css`、按钮的默认样式、提示的 warning 样式和 info 样式、确认按钮 AlertDialogAction 的 variant、图表提示 ChartTooltipContent（数值为 0 时也显示，名称和数值之间留出间距）。

## 国际化

界面文字用 vue-i18n 的组合式 API，语言包在 `packages/i18n`，有简体中文和英文：

- `locales/zh-CN.ts` 是类型来源，`en-US.ts` 标注为同一类型，两边的键对不上时 `pnpm typecheck` 会报错。
- 语言包按需加载：启动时只加载当前语言，切换时再加载另一种。语言菜单的名称写在 `locales/index.ts` 的 `languages` 里，用这种语言自己的名称（如“简体中文”、“English”），不翻译。
- 界面文字都用 `t()` 取，不写死在模板和代码里；加文案时两个语言包同时加同一个键。
- 键按作用域分：`ui` 放多个页面共用的词，`shell` 放外壳，每种枚举一个作用域（如 `status`、`role`），其余每个页面一个作用域。
- 数据里只放枚举值和中性的时间，显示时再翻译和格式化；计数用 vue-i18n 的复数写法；要把加粗的数字嵌进句子时用 `I18nT`。
- 客户自己的数据和标识（名称、对话、文档、日志等）和技术标识（模型名、文件路径、cron 表达式、时区名）不翻译。

## 语言约定

- TypeScript 和 Vue：
  - Vue 单文件组件用 `<script setup lang="ts">`；样式只写 Tailwind CSS 的类，不写 `<style>`，主题变量在 `packages/shadcn/theme.css`。
  - 组件用 shadcn-vue（reka-ui），shadcn-vue 有的不自己写；路由、查询、表格用 TanStack，样式用 Tailwind CSS，图标用 Lucide；图表用 Unovis，Unovis 没有的图形用 d3 的子模块扩展，和 Unovis 共用同一份 d3，不引用整个 `d3` 包。
  - 按需加载：路由按页面分包；图表、较重的对话框和抽屉用异步组件，首屏以下的内容进入可视区域再渲染；首屏要的数据在路由加载时预取，不串行等待。
  - 依赖写在用到它的包或应用的 `package.json` 里，写具体版本，不用 `catalog:`；工作区内的包写 `workspace:*`。
  - TypeScript 用 7；含 `.vue` 的包（`components`、`shadcn`、`apps/web`）用 6，因为 vue-tsc 3.3 还不支持 7。
  - 类型检查在根目录运行 `pnpm typecheck`，各包分别跑 `tsc --noEmit` 或 `vue-tsc --noEmit`。
- Go：日志用 `log/slog`，数据库驱动用 pgx，迁移用 goose，命令行用 cobra，各层用的库见[服务目录结构](#服务目录结构)；同名的包同时导入时用固定的别名；在服务目录运行 `go test ./...`、`golangci-lint run ./...` 和 `sqlc diff`。
- Python：用 uv 管理依赖和运行，命令行用 typer，各层用的库见[服务目录结构](#服务目录结构)；格式和 lint 用 ruff，测试用 pytest：`uv run ruff format`、`uv run ruff check`、`uv run pytest`。

## 接口约定

- 插件和外部应用的接口 `/v1/*`、网站接口 `/api/*` 都遵守[接入层.md 的通用约定](docs/layers/接入层.md#通用约定)：JSON、带时区的 ISO 8601 时间、`X-Request-Id`、错误格式 `{"error": {"code": "…", "message": "…"}}`。
- 契约是 `apps/api/docs/openapi.json`，由 api 的 `models` 和路由登记生成；web 的 `models`、`queries` 从它生成，见[目录结构](#目录结构)。

## 插件

- `plugins/` 下一个目录一个 Claude Code 插件，不属于 pnpm 工作区，也不套服务目录结构；根目录的 `.claude-plugin/marketplace.json` 登记它们。
- Python 3.12；脚本用 PEP 723 在文件头声明依赖，用 `uv run --script` 运行；测试在插件目录运行 `uv run --group dev pytest`。
- fork 来的上游文件原样保留，改动放在我们自己的模块里，按名字调用上游的函数。插件里的文字（清单、skill、脚本输出、README）直接写英文，和上游一致，不走语言包。
