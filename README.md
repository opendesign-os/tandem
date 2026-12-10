# Tandem

Tandem 把员工的 Claude Code 使用情况汇总给所在的组织：员工电脑上的插件采集使用统计和完整对话，经 api 写入统计库和私有 Langfuse，用量按仓库等标签归属到项目。员工在报表网站看自己的报表，管理层按单元、项目或汇报线看授权范围内的报表；对话只有对话审阅者能在网站上看，并且可以一键关闭上传。员工另有两个本机命令：生成本周 AI 周报、搜索以前的对话。

Tandem 自带一套通用的组织与权限系统，一套部署服务多个组织，组织之间数据隔离：员工从外部应用进入网站，部署也可以对接一个 OIDC 身份提供方，让员工直接登录、按邮箱进入自己是成员的组织；部署内置一个系统管理员，管理组织和系统设置，排查问题时可以模拟某个组织的一名成员；组织用单元、用户组和项目描述自己，用角色和范围授权；身份提供方可以用 SCIM 同步成员和用户组；外部应用用 API key 接入，可以注册组织和成员、删除组织的数据、给成员和角色签发 key，用 key 调用网站接口或用一次性登录链接把员工直接带进 Tandem。

本文是项目的总文档；架构每一层的详细设计在 [docs/layers/](docs/layers/) 下单独成文。

> 背景：员工各用各的 Claude，公司看不到谁在用、用了多少、用在哪里，有人的订阅额度用不完。Tandem 分五层：AI 使用、上下文、任务、Agent、对外，本项目属于“AI 使用”这一层。

## 目录

- [范围](#范围)
- [总体架构](#总体架构)：组件与部署、端到端流程、数据去向、运维
- [设计原则](#设计原则)
- [关键决策](#关键决策)
- [调研结论](#调研结论)：账号类型、全员推广、额度百分比
- [术语](#术语)
- [来源](#来源)

## 范围

覆盖用公司 claude.ai 账号使用的 Claude Code，本机和云端分开统计：

- 本机：Windows 和 macOS 电脑上的命令行、VS Code 和 JetBrains 插件、Desktop 的 Code 模式。插件经 claude.ai 的托管设置统一下发，统计和对话都上报。
- 云端：claude.ai 上的 Claude Code 云端会话、Cowork 和聊天。Team 组织里聊天和 Cowork 已经合一，都在 Anthropic 的云端环境里运行。插件经 claude.ai 的组织插件从公司的私有插件仓库同步，统计和对话都上报（对话按组织的开关），见[claude.ai 云端](#claudeai-云端)。

不在范围内：

- Linux 电脑；
- 用 Console API key 登录的 Claude Code：收不到 claude.ai 的托管设置；
- Cowork 不运行 hook 的那种运行模式：这部分用量统计不到，见[claude.ai 云端](#claudeai-云端)；
- claude.ai 上还没有关联到成员的账号：它的统计不入库；
- 桌面客户端、额度百分比（见[额度百分比](#额度百分比)）；
- Langfuse 的部署和运维：由 SRE 负责；
- 统计库所在的 Postgres 的部署、运维和备份：用外部的实例，由它的维护方负责，Tandem 只用其中的 `tandem` schema；
- 域名、TLS 和对公网的反向代理：由部署环境提供，生产是公司统一的前端代理加 Dokploy 自带的 Traefik；
- Teams 和邮件聚合；
- 公司 skill 库及其查重、升级；
- 教练、上下文层、用途分类；
- 身份提供方本身：Tandem 可以对接一个 OIDC 身份提供方，并提供 SCIM 接口，身份提供方里的配置由 IT 负责；
- 外部应用本身：各在自己的仓库里，只通过 API key 调用 Tandem；MSPbots 平台就是通过这样一个外部应用接入的。

## 总体架构

<img src="docs/images/总体架构.svg" alt="总体架构">

| 层 | 位置 | 职责 | 详细设计 |
|---|---|---|---|
| 端侧层 | 员工电脑 | 插件 tandem-plugin：读取对话记录，生成统计事件和对话 trace，断点续传；没有有效令牌时自动打开登录页；本机命令 `/tandem-weekly`、`/tandem-find`、`/tandem-login` | [端侧层.md](docs/layers/端侧层.md) |
| 接入层 | Dokploy 集群：api | api 的接收网关：个人令牌、插件授权（授权码加 PKCE、设备授权）和 API key 鉴权，限流、请求体上限、字段校验，统计交给服务层，对话转发给 Langfuse，下发开关和上报排除，接收 SCIM 同步 | [接入层.md](docs/layers/接入层.md) |
| 服务层 | Dokploy 集群：api | 组织、登录和系统管理员、外部应用接入、入库和归属、费用估算、统计口径、报表查询、令牌、周报分享、删除申请、读取对话、定时任务；权限都经组织与权限判断 | [服务层.md](docs/layers/服务层.md) |
| 数据层 | 外部的 Postgres、SRE 的 Langfuse、员工电脑 | 统计库（Postgres 16 的 `tandem` schema）；私有 Langfuse（对话 trace）；员工电脑上的发送进度、开关缓存和搜索索引 | [数据层.md](docs/layers/数据层.md) |
| 展示层 | 浏览器：web | 报表网站的界面：登录页、我的报表、我的插件、我的 API key、周报、管理层报表、管理后台（组织与权限、接入、插件和数据）、系统区域 | [展示层.md](docs/layers/展示层.md) |
| 基础设施层 | Dokploy 集群 | Dokploy 上的运行方式、对入口和数据库的要求、配置和密钥、CI/CD、监控、运维手册；部署步骤在 [DEPLOY.md](DEPLOY.md) | [基础设施层.md](docs/layers/基础设施层.md) |

贯穿各层：

- 安全与隐私：数据分级、上传范围和告知、威胁和控制、访问控制、密钥管理、删除和回退，见[安全与隐私.md](docs/layers/安全与隐私.md)。
- 组织与权限：单元、成员、用户组、项目，角色、授权和范围，can 和 scope 两个判断，开关、标签和归属，API key、SCIM、审计，以及唯一的扩展点注册表，见[组织与权限.md](docs/layers/组织与权限.md)。

### 组件与部署

| 组件 | 部署 | 所属层 | 技术 | 职责 |
|---|---|---|---|---|
| 插件 tandem-plugin | 员工电脑；经 claude.ai 的托管设置统一下发 | 端侧层 | Python 3.12 + uv，fork 自 Langfuse 官方插件，沿用上游代码 | 三个 hook 采集统计和对话、断点续传；本机命令；用插件授权绑定员工：没有有效令牌时自动打开浏览器登录页，登录后自动绑定，也可以用用户码；令牌存在 Windows 凭据管理器 |
| web | 构建产物打进 api 的镜像，由 api 作为静态文件提供 | 展示层 | Vue 3 单页应用 | 报表网站的界面 |
| api | Dokploy 集群里的一个 Swarm 服务 | 接入层、服务层 | Go；标准库 net/http、pgx、goose、sqlc、go-oidc 和 x/oauth2（OIDC 登录）、elimity-com/scim（SCIM 2.0）、robfig/cron v3（定时任务） | 在 39300 端口提供 HTTP：插件和外部应用的接口 `/v1/*`、身份提供方的 SCIM 接口 `/scim/v2/*`、转发到 Langfuse 的 `/lf/*`、网站接口 `/api/*`、web 的静态文件；在进程里运行定时任务：清理、沉默检测、重新归属、刷新模型价格 |
| 统计库 | 外部的 Postgres，Tandem 只用其中的 `tandem` schema | 数据层 | Postgres 16 | 统计和管理数据；schema 手动建，表由 api 启动时迁移 |
| Langfuse | SRE 部署和维护 | 数据层 | Langfuse 自建 | 存对话 trace；api 只配置它的地址和项目密钥 |

<img src="docs/images/部署拓扑.svg" alt="部署拓扑">

- Tandem 只交付一个 api 镜像（带着 web）：Dokploy 从仓库按 `apps/api/Dockerfile` 构建，部署在它管理的 Swarm 集群里，步骤见 [DEPLOY.md](DEPLOY.md)。api 只在 39300 端口提供 HTTP；域名、TLS 和对公网的入口由部署环境提供：公司统一的前端代理终止 TLS，转给 Dokploy 自带的 Traefik，再由它把 `https://tandem.mspbots.ai` 转给 api。本地用 `deploy/compose.yaml` 一键启动。
- 员工电脑和浏览器只连 Tandem 的域名（登录时浏览器另外跳到上层应用或身份提供方），不直接连 Langfuse；对话的写入、读取和删除都经过 api。
- 监控用 Uptime Kuma，CI 用仓库所在平台自带的，见[基础设施层.md](docs/layers/基础设施层.md)。
- 技术选型按本系统的需要定，不受公司现有应用框架约束；应用框架可以换，接口和数据模型不变。
- 仓库的目录结构和各应用的代码结构见 [AGENTS.md](AGENTS.md#目录结构)；运行见各应用的 README，部署见 [DEPLOY.md](DEPLOY.md)。

### 端到端流程

员工从安装到出现在报表里，以及日常管理和外部应用接入，经过下面几个流程：

| 流程 | 何时 | 在哪 | 做什么 |
|---|---|---|---|
| [组织下发](docs/layers/端侧层.md#组织下发) | 上线时设一次 | claude.ai 后台、员工电脑 | Owner 在 claude.ai 的托管设置里登记插件市场 mspbots、启用 tandem-plugin、预填登录地址，步骤见[插件 README](plugins/tandem-plugin/README.md#rolling-out-to-the-organization)；IT 给每台电脑预装 git 和 uv → 员工用公司的 claude.ai 账号启动 Claude Code 时自动安装插件 |
| [绑定](docs/layers/端侧层.md#登录) | 员工第一次使用，或换电脑、令牌失效时 | Claude Code、报表网站 | 会话开始时插件发现没有令牌，或网关拒绝了令牌，就在本机回环地址上等回调，打开浏览器到登录地址（插件配置 `TANDEM_LOGIN_URL`，默认是 Tandem）的 `/authorize`；没登录成功时一天最多自动打开一次，员工可以随时运行 `/tandem-login` 重新打开，或运行网站绑定步骤里给出的 `/tandem-login <登录地址>` 从那个网站登录 → 员工登录后页面替他签发授权码，浏览器跳回本机，插件用授权码和 PKCE 的 code_verifier 换取个人令牌，存进 Windows 凭据管理器；在 `/tandem-login` 里选用户码，或这台电脑没有浏览器时，插件改为显示登录地址的 `/device` 和用户码，员工核对后确认 → 令牌属于登录人当前的组织和成员 → 不用重开 Claude Code，这一轮结束时就开始上报，“我的插件”显示最后上报时间；下次会话开始时插件在后台补报本机 30 天内的历史会话 |
| [统计上报](docs/layers/接入层.md#post-v1events) | 一轮被下一次提问或会话结束确认完成后 | Stop hook → api → 统计库 | Stop hook 读取新增的对话记录，按官方插件的规则切分轮次，生成带标签（仓库、文件夹、`.tandem.json` 里的项目）的统计事件，调用 `POST /v1/events`；api 校验令牌和字段后入库，按标签归属项目并算出估算费用，报表立刻能看到 |
| [内容上报](docs/layers/接入层.md#lf-内容转发) | 每轮对话结束，内容通道开着时 | Stop hook → api → Langfuse | 同一个 Stop hook 在子进程里运行官方插件的 hook，按官方格式生成 trace，发到 `/lf/*`；api 把个人令牌换成 Langfuse 项目密钥再转发 |
| [断网补发](docs/layers/端侧层.md#发送和断点续传) | 发送失败后 | 插件 | 统计事件留在待发列表，下一轮或下次启动时补发，发完再上传对话；Claude Code 保留 30 天的对话记录，补发从记录里取 |
| [开关](docs/layers/组织与权限.md#开关) | 管理员修改组织、单元或项目上的开关 | 管理后台 → api → 插件 | api 立即生效：内容通道从令牌所属成员的所在单元开始取开关，关闭时直接丢弃对话；插件下次启动时拉到新的开关 |
| [上报排除](docs/layers/接入层.md#上报排除) | 系统管理员新增或删除排除项 | 系统区域 → api → 插件 | api 立即生效：入库时丢弃命中的统计，有排除项的成员转发对话时只放行已入库、没命中的会话；插件下次会话开始时拉到排除项，在本机丢弃命中的统计，命中过的会话不再上传对话 |
| [归属](docs/layers/组织与权限.md#标签和归属) | 每轮入库时；新建项目、改规则、归档或恢复项目后 | api | 入库时先看 `.tandem.json` 里写的项目，再按项目的规则匹配仓库和文件夹，决定这一轮属于哪个项目 → 项目或规则变了以后，定时任务把保留期内的轮次重新归属 |
| [看报表](docs/layers/展示层.md#页面) | 随时 | web → api → 统计库 | 员工和管理层从外部应用进来（一次性登录链接，或外部应用签发的 key），配了 OIDC 时也可以直接登录网站；api 在当前组织里按所选范围和调用方的授权查询统计库 |
| [看对话](docs/layers/展示层.md#管理后台-admin) | 排查问题时 | web → api → 统计库、Langfuse | 对话审阅者在“对话”页面看授权范围内的会话列表，可按成员、项目、时间筛选和搜索，列表来自统计库，个人报表的最近会话里也能直接打开；打开一个会话时 api 用项目密钥按会话 ID 调用 Langfuse API 读取，每次打开记入审计 |
| [删除](docs/layers/服务层.md#删除申请) | 员工提交申请 | 管理后台 → api | 有处理权限的人处理：删除统计库和 Langfuse 里的数据、吊销令牌、记入审计 |
| [SCIM 同步](docs/layers/基础设施层.md#scim-同步) | 组织开启后，身份提供方定期同步 | 身份提供方 → api | 组织管理员在 SCIM 页面新建一把 key，填进 Entra 或 Okta → 身份提供方新建、更新和停用成员，同步用户组和组成员 |
| [外部应用接入](docs/layers/服务层.md#外部应用接入) | 外部应用上线时；之后成员变化或员工要进入 Tandem 时 | 外部应用 → api | 系统管理员给外部应用一把系统级 API key → 外部应用按外部 ID 注册组织和成员，成员的角色、单元、经理等一并同步 → 员工在外部应用里进入 Tandem 时，外部应用给他签发一把短期的用户级 key（按角色进入时签发组织级 key）调用网站接口，或创建一次性登录链接让浏览器整页跳过去 |

### 数据去向

| 数据 | 级别 | 存在哪里 | 谁能看 | 保留多久 |
|---|---|---|---|---|
| 使用统计 | 内部 | 统计库 | 本人；同一组织里有 `tandem.reports.read` 的人看它覆盖的范围 | 2 年 |
| 对话内容 | 机密 | 私有 Langfuse | 对话审阅者，在报表网站上查看 | 90 天 |
| 周报分享 | 内部 | 统计库 | 本人和本人的经理 | 2 年 |
| 个人令牌、API key | 秘密 | 个人令牌在员工电脑的系统凭据库（Windows 凭据管理器、macOS 钥匙串），API key 由外部应用或员工自己保管；统计库只存 SHA-256 | — | 吊销或过期为止 |
| api 的密钥和系统管理员密码 | 秘密 | api 的环境变量：生产在 Dokploy 应用的 Environment Settings，本地在 `apps/api/.env` | — | 轮换为止 |
| 发送进度、搜索索引 | 个人 | 员工电脑 | 本人 | 卸载插件即删除 |

### 运维

- 巡检：每天看沉默名单；每周用 Claude 官方看板核对活跃人数和会话数。统计库的备份由数据库的维护方负责。
- 关闭内容通道：在管理后台关闭，立即生效。
- 上报排除：系统管理员在系统区域新增排除项，立即生效；已入库的数据不受影响，要删除时走删除申请或删除组织。
- 令牌：员工可以自己吊销；成员停用时，系统自动吊销他的全部令牌。
- API key：在网站上或用上一级的 key 吊销，60 秒内生效；成员停用时一并吊销，组织停用后它的 key 在校验时失效。
- 删除组织：外部应用用带 `system.organizations.delete` 的系统级 key 调用 `DELETE /v1/organizations/{organization}`，删除这个组织的统计、对话、成员和 key，只留审计。
- 发布：合并到 `main` 后 Dokploy 自动构建和部署 api（含 web），见 [DEPLOY.md](DEPLOY.md#更新)；插件和 api 一起发布，插件改了登录或上报的约定时，同一次发布把 `min_plugin_version` 的默认值调到新版本。
- 故障：api 不可用时，员工照常使用 Claude Code，恢复后插件自动补发。

各类操作的步骤见[基础设施层.md](docs/layers/基础设施层.md#运维手册)。

## 设计原则

- 沿用上游：采集器和内容通道都跟 Langfuse 官方插件保持一致，只改上报地址、身份、服务端开关和脱敏。
- 统计和内容分开：统计通道只含白名单字段，不含邮箱和原文；内容通道可以一键关闭，关闭后对话不离开员工电脑。
- 身份由登录确定：网站上的成员身份只来自身份提供方验证过的邮箱，或者外部应用为本人签发的 key 和一次性登录链接；个人令牌要员工本人登录后在网站上签发授权码或确认用户码才签发，员工无法冒用别人的身份，令牌可以吊销。
- 按组织隔离：成员、单元、项目、授权、开关和统计都只在本组织里；组织管理员、组织级 API key 和从外部应用进来的会话都出不了自己的组织；只有系统管理员能进入任意组织，进入时模拟这个组织的一名在职成员，所做的一切记入这个组织的审计。
- 密钥不下发：能读全部对话的 Langfuse 项目密钥只在 api 上，员工电脑和浏览器都拿不到。
- 不打扰使用：hook 一律 exit 0，三个 hook 都在后台运行，插件起的后台进程不带控制台窗口；api 不可用时照常使用，恢复后从断点补发。
- 报表只读统计库：报表页面只显示统计数字；关掉内容通道后报表照常可用。
- 能看的人尽量少：授权只给到需要的范围，授出的不超过自己有的；看对话是单独的对话审阅者角色，不含在组织管理员里，并且只能看覆盖范围里的；系统管理员只能经模拟成员看到这名成员能看的，员工告知里写明；管理层只看统计数字；只有带 `system.conversations.read` 的系统级 key 签发的 key 能带看对话的权限，而且不超过成员或角色本身的；查看对话、管理操作和导出都记入审计。
- 组织与权限通用：这套系统不含 Tandem 的业务，Tandem 只在注册表里声明资源、权限、角色、开关和标签，业务只调用 can 和 scope 两个判断；组织结构、授权和开关不为部门、小组等具体形态写死字段，新增组织形态、资源、权限、角色、范围类型、开关、标签或身份源都不改表结构和判断逻辑。

## 关键决策

| # | 决策 | 原因 | 详细设计 |
|---|---|---|---|
| 1 | 统计和内容分成两条通道 | 内容可以单独关闭；统计通道只含白名单字段，关掉内容通道后对话不离开员工电脑 | [端侧层.md](docs/layers/端侧层.md#统计事件) |
| 2 | 完整对话上传私有 Langfuse，可以一键关闭 | 排查问题要看完整对话；关闭后只剩统计通道 | [安全与隐私.md](docs/layers/安全与隐私.md#回退) |
| 3 | 采集器 fork Langfuse 官方插件 | 上游会持续跟进 Claude Code 对话记录格式的变化 | [端侧层.md](docs/layers/端侧层.md#插件结构) |
| 4 | 内容通道沿用官方插件：采集范围和格式都和上游一致；只在几处改动上游的行为：上传前在员工电脑上[脱敏](docs/layers/端侧层.md#脱敏)；模型调用的输入用上游的增量形式，只带这一步新增的内容；长会话分段断点续传，一段导出全部成功才记下位置，观测 ID 由观测的身份算出；fork 子代理只传它自己写的部分。默认上传全部对话、每个字段都不截断，组织可以在开关里关闭上传或设截断长度 | 和上游一致，合并上游更新时改动少；排查问题和改进用法要看完整的对话和工具结果，需要控制体积时再由组织设长度。上游的写法在真实会话里出问题（2026-12-05 用本机会话实测）：每次模型调用带上到当时为止的整段会话，145 MB 的对话记录要传 13 GB、图片引用 7.8 万次；一次读完新增内容、导出前就存进度、观测 ID 随机，长会话一次传不完，中断后跳过或重复；fork 子代理继承父代理的对话，被重复上传并无限递归，官方插件 v1.2.2（2026-12-05 查阅时的最新版）不支持 | [端侧层.md](docs/layers/端侧层.md#对话-trace) |
| 5 | web 只做界面，构建成静态文件打进 api 的镜像，由 api 提供；api 负责全部接口和到 Langfuse 的转发 | 鉴权、业务和密钥都集中在 api；界面和接口一起发布，版本始终一致 | [组件与部署](#组件与部署) |
| 6 | 插件只连 api，由 api 转发到 Langfuse | 项目密钥能读全部对话，不能放到每台电脑上；身份由令牌决定 | [接入层.md](docs/layers/接入层.md#lf-内容转发) |
| 7 | Langfuse 用 SRE 维护的实例，api 只配置地址和项目密钥 | 不用自己部署和运维 Langfuse | [数据层.md](docs/layers/数据层.md#私有-langfuse-的数据) |
| 8 | 对话只在报表网站上给对话审阅者看：会话列表来自统计库的会话和轮次，打开会话时 api 用 Langfuse 项目密钥按会话 ID 读取，Tandem 不保存对话，也不另外管理 Langfuse 账号 | 谁能看对话由授权决定；项目密钥只在 api，浏览器拿不到；列表不用逐个查 Langfuse，统计库里的会话和 Langfuse 的会话用同一个 Claude Code 会话 ID | [展示层.md](docs/layers/展示层.md#管理后台-admin) |
| 9 | 报表只读统计库 | Langfuse 没有“只看自己”的权限，也不是报表数据库；关掉内容通道后报表照常可用 | [数据层.md](docs/layers/数据层.md#数据约定) |
| 10 | 只用 SessionStart、Stop、SessionEnd 三个 hook，工具数据从对话记录里取 | 对话记录里已有全部工具信息；不必每次调用工具都多起一个进程，Windows 上不拖慢工具调用 | [端侧层.md](docs/layers/端侧层.md#hook-处理流程) |
| 11 | Tandem 是插件的 OAuth 2.0 授权服务器，公开客户端 `tandem-plugin` 有两种绑定形式，都由 `/v1/token` 签发同一种个人令牌：默认是授权码加 PKCE（RFC 6749、RFC 7636），回调到本机回环地址（RFC 8252），员工在登录地址的 `/authorize` 登录后自动绑定；也可以用设备授权（RFC 8628），员工在登录地址的 `/device` 核对用户码后确认。登录地址是插件配置 `TANDEM_LOGIN_URL`，默认等于 `TANDEM_URL`；上层应用用系统级 key 签发的员工的用户级 key 调用 `POST /api/me/authorizations` 和 `/api/me/device`，自己实现这两个页面就能接入，Tandem 不登记上层应用 | 员工在浏览器里登录一次就完成绑定，不用手抄码；授权码只送到员工自己电脑的回环地址，PKCE 让截到授权码的人换不到令牌，所以签发时不用再确认；没有本机浏览器（SSH、无图形界面）时仍可用用户码；标准协议，任何上层应用都能用同一套授权；令牌可以吊销 | [接入层.md](docs/layers/接入层.md#插件授权) |
| 12 | 统计断点续传靠对话记录加进度文件 | Claude Code 本来就保留 30 天的记录，统计通道不用另建本地数据库 | [端侧层.md](docs/layers/端侧层.md#发送和断点续传) |
| 13 | 本机命令在员工当前会话里以 skill 方式运行，重活交给本机脚本 | 不另起进程，用量自然计入统计 | [端侧层.md](docs/layers/端侧层.md#本机命令) |
| 14 | 费用按 API 标价估算，入库时算出；入库时还没有价格的用量（价格表还没取到，或模型还没有价格），每次同步价格表后自动补上；价格来自 Langfuse 的模型价格表，Tandem 不另存价格 | 官方的用量和账单数据延迟 4–24 小时，报表要在使用后 20 分钟内看到数据；Langfuse 随版本内置各家模型的价格，缺的在 Langfuse 里补自定义模型，Tandem 和 Langfuse 用同一份价格；api 刚启动、Langfuse 暂时不可用或新模型还没有价格时入库的用量，不会一直按 0 计入费用 | [服务层.md](docs/layers/服务层.md#费用估算prices) |
| 15 | 不做额度百分比 | 要读取员工本机的登录凭据、调用非公开接口，安全上不可取；Team 席位没有官方渠道 | [额度百分比](#额度百分比) |
| 16 | 电脑上的插件经 claude.ai 的服务端托管设置（Managed settings）下发：`extraKnownMarketplaces` 登记本仓库的插件市场 mspbots，`enabledPlugins` 启用 `tandem-plugin@mspbots`，`pluginConfigs` 预填 `TANDEM_LOGIN_URL`。claude.ai 上的插件经 Plugins & skills 的组织同步下发，同步的是公司私有插件仓库 MSPbotsAI-plugins-official 里的那份副本 | 托管设置在 claude.ai 后台设一次就下发到全员电脑，不用动每台电脑，员工关不掉；插件装好后自动打开登录页，员工登录一次就绑定身份。云端会话、Cowork 和聊天不读托管设置，只装组织同步的插件。组织同步只支持私有或内部仓库，本仓库是公开的，所以同步公司私有仓库里的副本。同步来的插件是 `tandem-plugin@synced`，skill 脚本的回退数据目录和 hook 的不一样；云端只有 `/tandem-login` 用到 skill 脚本，它的文件自成一套，不受影响（2026-12-10 查阅）。【需实测】同一台电脑上两份都装了时，hook 是否只跑一份 | [端侧层.md](docs/layers/端侧层.md#组织下发)；步骤见[插件 README](plugins/tandem-plugin/README.md#rolling-out-to-the-organization) |
| 17 | 用 Dokploy 部署：从仓库按 `apps/api/Dockerfile` 构建一个镜像，在 Dokploy 管理的 Swarm 集群里运行一个副本，合并到 `main` 后自动构建部署；多节点时配镜像仓库，或把 api 限定在构建镜像的节点上；Postgres、Langfuse 和身份提供方都用外部的，统计库只用一个 `tandem` schema，schema 由运维手动建，api 不建 schema、只迁移表；本地用 `deploy/compose.yaml` 一键启动 | 部署环境已有 Dokploy 集群，构建、发布、域名和证书都由它管；Tandem 不运维数据库，只要一个 schema 和对它有权限的账号；部署步骤单独写在 [DEPLOY.md](DEPLOY.md) | [基础设施层.md](docs/layers/基础设施层.md) |
| 18 | 文档：总文档一份 + 每层一份；图片只存 SVG | 便于整体阅读；SVG 体积小、可改文字、能看 diff | [AGENTS.md](AGENTS.md#文档规范) |
| 19 | 组织与权限做成通用的系统：不含 Tandem 的业务，Tandem 只在注册表里声明资源、权限、角色、开关和标签，业务只调用 can（能不能）和 scope（能对哪些）两个判断 | 新增组织形态、资源、权限、角色、范围类型、开关、标签或身份源都不改表结构和判断逻辑；判断只有两个入口，接口、列表和报表的结果一致（参照 Zanzibar 和 OpenFGA 的 Check、ListObjects） | [组织与权限.md](docs/layers/组织与权限.md) |
| 20 | api 用 Go 实现，按仓库统一的服务目录结构分层；接口用 huma 登记在标准库的 ServeMux 上；统计库的表结构用 goose 的 SQL 迁移，查询用 sqlc 生成；用 Langfuse 项目的 API key 访问 Langfuse，读对话用 v2 观测接口 | 编译成一个静态二进制，镜像小、启动快；标准库自带 HTTP 服务、反向代理和跨站请求保护，huma 从 models 和路由登记生成契约；表结构只有一份，查询和表对不上时生成代码就会报错；Langfuse v4 起旧的读取接口已弃用 | [apps/api/README.md](apps/api/README.md) |
| 21 | 接口契约只有一份：api 从代码生成 `docs/openapi.json`，web 的 `models`、`queries` 用 Orval（8.51）从契约生成：`models` 是 zod 模型和由它推出的类型，和 api 的 `models` 是同一份数据模型；`queries` 是请求函数和 TanStack Vue Query 的代码 | 前后端的字段和类型不会对不上，接口改了重新生成即可；数据模型和调用接口的代码分开，依赖只有 queries 到 models 一个方向；Orval 不依赖 TypeScript 编译器，能和 TypeScript 7 一起用 | [AGENTS.md](AGENTS.md#目录结构) |
| 22 | Tandem 自带组织和成员，数据按组织隔离；网站登录可以对接一个 OIDC 身份提供方（授权码加 PKCE），三个环境变量要么都配、要么都不配：配了时身份就是 ID token 里验证过的邮箱（转小写），不做 claim 映射，不存用户表，成员关系决定能进哪些组织；不配时网站只开放系统管理员登录，成员从外部应用进入，登录页按 `GET /api/auth/methods` 显示开放的登录方式；成员由 Tandem 生成的成员 id 标识，邮箱只是成员的属性，授权主体、经理、审计的操作人和对象、接口路径和 Langfuse 的用户标识都用成员 id；另有一个内置的系统管理员，用部署时设置的密码登录 | 一套部署服务多个组织，一个身份提供方覆盖所有人，配置只有三个环境变量；只从上层应用进入时不需要身份提供方；停用一个人在身份提供方或停用成员即可；成员改邮箱不影响授权、审计和对话；不依赖别的平台的账号体系；系统管理员不依赖身份提供方，身份提供方出问题时也能管理（参照 Bifrost 网关的做法：环境变量给的管理员密码，加 OIDC 单点登录；2026-12-03 查阅） | [服务层.md](docs/layers/服务层.md#登录auth) |
| 23 | 外部应用和身份提供方用 API key 接入，API key 分系统级、组织级、用户级，带注册表里的权限：只能创建低一级的 key，权限只收窄；组织级 key 按角色签发，在整个组织上生效；用户级 key 代表这个人，取他的权限和 key 的权限的交集，系统级 key 能给任何组织的在职成员签发；组织级和用户级一定有有效期，最长 365 天，只带注册表里声明为可以长期有效的权限（目前只有 `tandem.events.write`）的组织级 key 可以不设有效期；组织级 key 按角色签发（只带 `iam.scim`、`iam.links.write` 或 `tandem.events.write` 的 key 分别用预置角色 `scim`、`login`、`cloud`）；只有带 `system.conversations.read` 的系统级 key 签发的 key 能带看对话的权限；网站接口 `/api/*` 也认组织级和用户级 key，系统级 key 签发的用户级 key 视同成员本人的会话，外部应用不另做令牌交换；成员停用时吊销他的令牌和 key，别的 key 签发的 key 过期或吊销后由定时任务删除 | 外部应用只拿到需要的权限，和网站用同一套权限判断；外部应用自己维护“以某人或某角色进入”，Tandem 只签发 key 和按 key 鉴权；泄露的影响限定在一个组织或一个人；key 带级别前缀和校验位，格式错误不用查数据库就能拒绝；云端 key 写在插件里发给全员，到期会让全公司的云端上报同时停掉，换 key 又要发新版插件，而它只能上报、读不到数据，所以可以不过期（2026-12-10 用户的要求） | [组织与权限.md](docs/layers/组织与权限.md#api-key) |
| 24 | 外部应用用一次性登录链接把员工带进 Tandem：只能用一次，60 秒内有效，会话只在链接的组织里 | 员工在外部应用里点一下就进来，不用再登录一次；外部应用出不了自己的组织 | [服务层.md](docs/layers/服务层.md#一次性登录链接) |
| 25 | 定时任务在 api 进程里运行（robfig/cron v3），用 Postgres 的 advisory lock 保证每个任务只由一个 api 进程执行 | 部署只有一个 api 服务；任务直接调用服务层，不需要对外的接口和额外的密钥 | [服务层.md](docs/layers/服务层.md#定时任务tasks) |
| 26 | Tandem 不带反向代理：域名、TLS 和对公网的入口由部署环境提供（生产是公司统一的前端代理加 Dokploy 自带的 Traefik），api 只在 39300 端口提供 HTTP，并对所有请求检查 10 MB 的请求体上限 | 部署环境本来就有自己的入口和证书管理；Tandem 只交付一个 api 镜像 | [基础设施层.md](docs/layers/基础设施层.md#部署环境的反向代理) |
| 27 | 组织结构分三种：单元是任意层级的树，每个成员最多属于一个单元，用于汇总和授权；用户组是平铺的，只用于授权；项目横跨单元，用于归属用量。单元按 ID 和 ltree 路径存储，人和接口用 slug 路径指代 | 汇总和管理要唯一的归属，访问要灵活的分组，两者分开（参照 Google Workspace 的组织部门和群组）；客户、产品这类工作跨部门，放不进单元树；按 ID 存储，改名和移动不影响授权和开关，移动子树只要一条语句 | [组织与权限.md](docs/layers/组织与权限.md#模型) |
| 28 | 授权是主体 + 角色 + 范围：角色是权限的集合，有预置的和组织自定义的；范围是组织、单元、项目，以及相对的本人、所在单元、汇报线；授在节点上的对下级生效，生效的权限取全部授权的并集；授出的权限不能超过自己有的 | 参照 GCP IAM、Kubernetes RBAC、Grafana RBAC 和 GitLab 的自定义角色；一条授给用户组的相对授权就能让每位经理看自己的单元或汇报线，调动后自动跟着变；防止借授权和用户组提权 | [组织与权限.md](docs/layers/组织与权限.md#授权) |
| 29 | 看对话是单独的对话审阅者角色，不包含在组织管理员里 | 最小权限：管人和授权不等于能看对话；需要看的人单独授予，授予和每次查看都记入审计 | [组织与权限.md](docs/layers/组织与权限.md#预置角色) |
| 30 | 项目按标签归属：插件上报仓库、文件夹和 `.tandem.json` 里写的项目，入库时先按显式的项目、再按项目的规则决定一轮属于哪个项目；新建项目、改规则、归档或恢复项目后重新归属保留期内的数据；未归属的用量按仓库（不在仓库里的按文件夹）分开列出，每个都能直接建成带这条规则的项目；项目的预算只提示，不拦截 | 员工不用手动选项目；参照 FinOps 按标签分摊成本；规则改了历史数据跟着改，报表前后一致；项目要人来建，从未归属的用量直接建，不用猜规则怎么写 | [组织与权限.md](docs/layers/组织与权限.md#标签和归属) |
| 31 | 开关和标签都在注册表里声明：开关挂在组织、单元或项目上，取最近的节点，都没设时用默认值；内容通道的开关不能设在项目上 | 新增开关或标签不改表结构；某个单元或项目可以单独设报表时区；插件在上报前就要决定传不传内容，而项目要到入库时才归属 | [组织与权限.md](docs/layers/组织与权限.md#开关) |
| 32 | 身份提供方用 SCIM 2.0 同步成员和用户组，用只带 `iam.scim` 的组织级 key 认证；同步来的记录由 SCIM 维护，手动维护的不会被它停用，停用是软停用 | Entra、Okta 都原生支持 SCIM，入职、调动、离职自动同步；标准协议（RFC 7643、RFC 7644），不绑定某一家 | [组织与权限.md](docs/layers/组织与权限.md#scim) |
| 33 | 系统管理员只在系统区域有自己的权限；进入组织只能模拟这个组织的一名在职成员：看到的、能做的都和这名成员一样，经 can 和 scope 判断；只是不能替他创建凭据或行使他本人的权利（确认设备授权、个人 API key、令牌、周报分享、删除申请）。模拟的开始、切换和结束，以及模拟期间的操作，都记入这个组织的审计（操作人是系统管理员，详情里是被模拟的成员），系统审计里也有；员工告知里写明 | 参照 GitLab 管理员模拟用户和它的审计事件、Cal.com 的成员模拟（2026-12-03 查阅）：支持时要看到成员看到的样子并能代他处理问题；没有组织级的超级权限，权限仍走同一套判断；组织自己能看到谁在什么时候以谁的身份做了什么 | [组织与权限.md](docs/layers/组织与权限.md#系统管理员) |
| 34 | 返回集合的接口统一分页、筛选、排序、搜索和导出：`limit`（默认 50，最多 200）和不透明的 `cursor`（按 AIP-158 的语义实现：偏移量加查询条件的校验和，条件变了返回 400 `invalid_cursor`）；`sort` 一个字段，`-` 表示降序；`q` 搜索声明的字段；筛选直接用字段名，逗号分隔表示任一；`format=csv` 用同样的条件导出并记入审计；响应是 `{items, next_cursor, total, facets}`。每个资源在 api 的 models 里一处声明这些字段，契约从它生成 | 参照 Google AIP-132、AIP-158、JSON:API 的排序和 Stripe、GitHub REST 的列表筛选（2026-12-03 查阅）；网页的表格可以用服务端模式，筛选下拉直接显示分面的数量；同一个接口既能分页浏览也能导出，导出和页面看到的一致 | [接入层.md](docs/layers/接入层.md#列表接口) |
| 35 | 绑定后补报历史会话：插件第一次用一把令牌时，把本机 30 天内、还没处理过的会话登记为待补发，统计和对话（内容通道开着时）按补发的规则在后台陆续发出 | 员工一绑定就能看到最近一个月的用量，不用从零积累；30 天是 Claude Code 默认保留对话记录的时间，也在网关接收事件的期限内；统计按 event_id、对话按 trace ID 去重，重新绑定不会重复计数 | [端侧层.md](docs/layers/端侧层.md#session-start后台运行) |
| 36 | 外部应用按外部 ID 注册组织和成员：同一个外部 ID 再注册就是更新，成员的角色（来源为 external 的授权）、单元、经理、时区、账号类型、状态一并同步；同邮箱、还没有外部 ID 的成员会被关联而不是重建；系统级 key 用 `system.members.write`、`system.members.read`，组织级 key 用 `iam.members.write`；删除组织的数据用 `system.organizations.delete`，删掉统计、对话（按成员 id 在 Langfuse 里删除）、成员和 key，只留组织记录和审计 | 外部应用是成员和角色的来源，重放注册不会产生重复；网站上手动授的角色不受同步影响；租户注销后数据能彻底删掉，审计仍可追溯 | [服务层.md](docs/layers/服务层.md#外部应用接入) |
| 37 | 插件装上就自动绑定：会话开始时没有令牌，或网关拒绝了令牌，插件在后台打开登录地址的 `/authorize`，员工登录后由插件的回环监听直接换取令牌；没登录成功时一天最多自动打开一次，`/tandem-login` 随时可以重新打开。令牌存在 Windows 凭据管理器（keyring），hook 每次运行时读取 | 托管设置装好插件后，员工只要在打开的页面上登录一次就开始上报；令牌仍要员工本人登录才签发，身份不会被冒用；令牌存在凭据管理器，只装了 Desktop 的员工也能绑定，写入后当场生效，不用重开 Claude Code | [端侧层.md](docs/layers/端侧层.md#登录) |
| 38 | 内容通道用本地持久队列顺序上传，不一次性并发：会话写进 diskcache 队列，全机唯一的后台 worker 按最旧优先逐个运行上游 hook，发完一个再发下一个，发成功才出队，超时的会话排到队尾、先发别的会话；去掉上游 flush 的 5 秒上限、改由子进程超时兜底，图片 8 个线程同时上传，请求体 gzip，遇到 429、5xx 或网络错误按 `Retry-After` 或指数退避把三个通道一起暂停 | 补发和多会话同时触发时也只有一个上传进程：不争锁、不因超时丢内容、不弹窗口，崩溃或重启可续，不突发大量请求；队列用成熟库 diskcache，不自研（参照 Langfuse SDK 的批量与背压、OTel 导出器的退避，2026-12-04） | [端侧层.md](docs/layers/端侧层.md#对话-trace) |
| 39 | 系统管理员可以设置上报排除：按组织、仓库、文件夹、项目或成员邮箱排除一部分会话，命中的统计和对话由插件在本机、api 在入库和转发时丢弃，不上报、不入库；只影响之后的上报，增删记入审计，成员能看到对自己生效的排除项 | 有些仓库、项目或人员（如客户的保密项目）的数据不应采集，在源头不采集比事后删除更彻底；只有系统管理员能改，排除项公开、有审计，员工看得到，不是隐蔽的例外；插件和 api 两道检查，插件还没拉到新的排除项时 api 照样丢弃 | [接入层.md](docs/layers/接入层.md#上报排除) |
| 40 | 组织管理员可以删除一个会话：在报表的最近会话里删掉它在 Langfuse 里的对话和统计库里的轮次、用量，记入审计；系统管理员模拟成员时也可以，不管被模拟的成员有没有这个权限；API key 不能带这个权限 | 员工把私人内容带进了会话时只删这一个会话，不必走删除全部数据的删除申请；删除不能恢复，只给组织管理员；系统管理员排查问题时可以代为处理；外部应用不经人工操作不能删数据 | [组织与权限.md](docs/layers/组织与权限.md#tandem-的权限) |
| 41 | 对话上传前在员工电脑上脱敏：用 gitleaks v8.30.1 的规则（原样放在插件里）加三条自己的规则（URL 里的密码、密码赋值、Authorization 头）找出密钥，换成 `[REDACTED:<规则>]`；作为 Langfuse SDK 的 mask，作用于每个观测和 trace 的输入、输出和元数据；规则出错或超时时 SDK 把整个字段换成占位，宁可少传 | 密钥常出现在命令、配置和工具结果里，传到 Langfuse 后能看对话的人都看得到，只能事后作废；在员工电脑上脱敏，认得出的密钥不离开电脑；gitleaks 是用得最广的开源密钥扫描工具（MIT），规则有人持续维护，自己只补它不管的密码；用本机 53.7 MB 会话实测每秒约 1 MB、误报很少（2026-12-06），在后台上传进程里运行，不影响使用 | [端侧层.md](docs/layers/端侧层.md#脱敏) |
| 42 | 统计事件带每轮的 effort：插件取这一轮最后一条记了 effort 的 assistant 记录，优先用 `perTurnEffort`，没有时用 `effort`；只认 low、medium、high、xhigh、max 五档，认不出或没有记录时不带这个字段；同时带上记下这个档位的那条回复所用的模型 `model`，跳过 `<synthetic>` 合成回复，取不到时不带。报表按模型和档位汇总轮数、token 和估算费用（token 和费用是这些轮次的合计，含子代理用的其他模型），没有记录档位的轮次另成一项，记录了档位但没有模型的（0.11.0 以前的插件上报的）显示为未记录模型。对话记录里这一轮没有 effort 时，取 Stop hook 输入里的 `effort.level`，只补给这次 Stop 结束的那一轮（电脑上是这时还没关闭的那一轮，claude.ai 上是当场发出的这一轮）；模型先取那一轮最后一条非合成回复的，没有时用 Stop 输入里的 `model` | 管理层要知道哪个模型的高档 effort 用了多少轮、花了多少，effort 是对主对话的模型设的，所以模型取记下 effort 的那条回复，而不是这一轮用量里的模型；对话记录的 assistant 记录里带着 `effort` 和 `perTurnEffort`（Claude Code 2.1.330–2.1.336 写的本机记录，2026-12-07 查阅）。Cowork 交给 hook 的对话记录是一份副本，里面没有 effort，也没有 `promptId`，Stop 的输入里有档位（2026-12-10 实测）；Stop 时这一轮还没关闭，要等下一轮开始或会话结束才发出，所以按这一轮提问那条记录的 `uuid` 把档位记在进度文件里，到时只补给这一轮，同一轮有多次 Stop 时以第一次为准。【需实测】Cowork 多轮对话里，Stop 时没关闭的那一轮就是刚答完的这一轮。【需实测】两个字段的区别和有没有官方说明：本机记录里两者只出现过相同或一方为空 | [端侧层.md](docs/layers/端侧层.md#统计事件) |
| 43 | 网关转发对话时给每个 span 盖上身份：用户标识仍是成员 id，另在 metadata 里写成员的 `member.email`、`member.name`、`member.external_id` 和组织的 `organization.name`、`organization.external_id`，值为空的不写；外部 ID 是外部应用注册时给的，对接 Logto 的应用里就是 Logto 用户的 sub 和租户 ID。插件传来的用户标识和 member、organization 开头的 metadata 一律去掉；经云端 key 上传的另加 `member.credential=key` 和 `member.account_uuid`（见 47） | 在 Langfuse 里看对话要知道是谁、属于哪个租户，不用回 Tandem 查成员 id；身份只认令牌，插件冒充不了。Langfuse v4 把 `langfuse.trace.metadata.*`、`langfuse.observation.metadata.*` 和整段 JSON 的 `langfuse.trace.metadata` 平铺进同一份 metadata（本地 Langfuse v4 实测，2026-12-07），它的 OTel 入库代码还收 `langfuse.metadata` 和 `ai.telemetry.metadata.*`（读本地 worker 的 OtelIngestionProcessor，2026-12-07），所以这几处都要去掉。【需实测】生产的 Langfuse 切到 v4 写入模式前，这些键是否同样平铺。代价：姓名和邮箱对能进 Langfuse 项目的人可见，经云端 key 上传的还带 claude.ai 账号 UUID | [接入层.md](docs/layers/接入层.md#lf-内容转发) |
| 44 | 删除申请通过时只删他在这个组织的统计、周报和对话，吊销令牌，不停用成员；成员照常在职，插件重新连接后继续上报 | 删数据和离职是两回事：员工要清掉已上报的内容，不等于不再使用；离职由停用成员处理（外部应用、SCIM 或管理后台） | [服务层.md](docs/layers/服务层.md#删除申请) |
| 45 | 插件自己准备 uv：三个 hook 和三个 skill 都经插件的启动器运行（Windows 是 `hooks/uv.ps1`，macOS 是 `hooks/uv.sh`，见 46），它先在 PATH 和 uv 常见的安装目录里找 uv；都没有时，SessionStart 用 uv 官方安装器（固定 0.13.10）装到用户目录并加入用户 PATH，一小时内最多试一次，输出写进插件数据目录的 `logs/setup.log`；Python 和依赖照旧由 uv 第一次运行时准备 | IT 漏装 uv 或 PATH 没配好时，hook 静默失败，网站上却显示已连接（实例：uv 装在 `%USERPROFILE%\.local\bin` 但不在 PATH 里）；Claude Code 的插件没有安装时运行的脚本，最早能运行的是 SessionStart（2026-12-07 查阅）；hook 用 exec 形式（`args`，Claude Code 2.1.139 起）直接启动系统自带的 `powershell.exe` 或 `/bin/sh`，不依赖 Git Bash 和 PATH 里的 uv | [端侧层.md](docs/layers/端侧层.md#hooksjson) |
| 46 | 插件支持 macOS：hooks.json 里每个事件挂两条 exec 形式的 hook，一条 `powershell.exe` 运行 `hooks/uv.ps1`，一条 `/bin/sh` 运行 `hooks/uv.sh`，两个启动器做同样的事（找 uv、SessionStart 时没有就装、再用它运行脚本）；三条 hook 都在后台运行，各自电脑上另一条找不到程序、静默失败。skill 的命令按系统选启动器。令牌在 macOS 上存进钥匙串，其余代码本来就按系统分支 | 公司有人用 Mac；hook 没有按操作系统区分的字段，exec 形式的 `command` 又只能是一个程序。实测（Claude Code 2.1.336，Windows）：找不到程序的后台 hook 什么也不显示，前台的 SessionEnd 会打印 `SessionEnd hook … failed: ENOENT`，所以 SessionEnd 也改成后台运行，实测照样跑完；macOS 的 `uv.sh` 和 skill 的放行规则取自只给 macOS 的 fork jeffery-gao-20260121/tandem-mac，它在 macOS 上跑通了全部测试、令牌存进了登录钥匙串（2026-12-09 实测）；【需实测】macOS 上找不到 `powershell.exe` 的那条同样静默、uv 换 Python 补丁版本后钥匙串是否弹窗 | [端侧层.md](docs/layers/端侧层.md#hooksjson) |
| 47 | claude.ai 上用组织级 key 加账号 UUID 上报统计和对话。插件看到 `CLAUDE_CODE_REMOTE=true` 就不读凭据库、不自动登录，用插件选项 `TANDEM_KEY` 里的组织级 key（预置角色 `cloud`，只有 `tandem.events.write`）调用 `/v1/config` 和 `/v1/events`；每个请求都带 `X-Claude-Account-UUID`，值取 `CLAUDE_CODE_ACCOUNT_UUID`。个人令牌的请求带着这个头时，Tandem 把账号记到这把令牌上（`tokens.account_uuid`）；key 的请求按账号找到最近用过的有效令牌，身份和本机一样，统计和对话都算到这名成员，`runtime` 标为 `cloud`，对话按成员生效的开关上传；内容通道 `/lf/*` 用 Basic 认证，用户名填账号 UUID、密码填 key，网关给这些对话的 metadata 加上 `member.credential=key` 和 `member.account_uuid`；没有关联的账号返回 403 `unbound_account`。一个账号以先关联的成员为准，别的成员的令牌再报同一个账号时不关联，记入审计；吊销令牌就解除关联。只用 claude.ai 的员工在聊天里运行一次 `/tandem-login`，用用户码登录，拿到的令牌只用来关联，不保存。云端每次 Stop 都按会话结束处理，答完的一轮当场发出；插件装好、账号关联以前的云端会话拿不到，以后重新打开的会话会把已有的记录一起发出。Claude Code 云端会话也这样上报，环境的网络设置要放行 Tandem，不能给 Tandem 的地址加 network secret：代理会把插件带的 key 换成 secret 的值。对话也走 key 是 2026-12-10 用户的选择，代价见原因一栏 | claude.ai 的云端环境没有凭据库、不能交互登录，组织同步的插件也不会向员工要选项，插件只能带一个大家共用的凭据；Cowork 和聊天不认 network secret（2026-12-10 实测）。账号 UUID 在 Cowork 的两种运行模式里都有，邮箱有时没有（anthropics/claude-code#113840）；Desktop 的 Code 标签页里也有同一个值，员工在本机登录时就关联好了。关联挂在令牌上，沿用令牌的签发、吊销、删除申请和离职处理；只加一个可空的列，老数据和老插件不受影响，不另建表。key 全员都能读到，所以只给它上报这一项权限：拿到 key 又知道别人账号 UUID 的人，能以别人的名义写入统计和对话，但读不到任何数据；这类对话都带着标记，审阅时看得出是经 key 上传的，见[安全与隐私.md](docs/layers/安全与隐私.md#威胁和控制)的 T23 | [端侧层.md](docs/layers/端侧层.md#claudeai-上的插件)、[接入层.md](docs/layers/接入层.md#组织级-key-代报) |
| 48 | 事件带运行位置的三个标签：`runtime` 取 `local` 或 `cloud`，看 `CLAUDE_CODE_REMOTE`；`entrypoint` 取对话记录里这一轮的 `entrypoint`，没有时用 `CLAUDE_CODE_ENTRYPOINT`；`origin` 取 `CLAUDE_CODE_SESSION_ORIGIN`。报表的“运行位置”按它们分出本机和云端，以及终端、Desktop、VS Code、Claude Code 云端会话、Cowork、聊天；没有 `runtime` 的老数据算本机 | 标签在注册表里声明，不改表结构；系统管理员可以按运行位置排除上报；老版本的 api 会丢掉不认识的标签，不会拒收事件；0.13.0 以前的插件只在电脑上运行 | [端侧层.md](docs/layers/端侧层.md#标签)、[服务层.md](docs/layers/服务层.md#统计口径) |

## 调研结论

以下结论依据 2026-11-30 查阅的官方文档，链接见[来源](#来源)。

### 账号类型

| | Team 席位 | Console 组织的个人 API key |
|---|---|---|
| 计费 | 每个席位包月，额度内不按美元计费 | 按 token 计费 |
| 报表里的“费用” | token × API 标价，标注“估算” | 实时显示同样的估算；官方账单要次日才能从 Admin API 取到 |
| 额度百分比 | 有意义，但不做（见[额度百分比](#额度百分比)） | 不适用，API 只有速率限制 |
| 全员强制安装 | 服务端托管设置、claude.ai 组织插件、托管设置文件、MDM | 只能用托管设置文件或 MDM |

api 和报表对两种账号的处理完全一样，成员记录里记一列“账号类型”就够了。插件只由 Claude 组织下发，用 Console API key 登录的 Claude Code 收不到，见[范围](#范围)。

### 全员推广

结论：电脑上的插件走 claude.ai 的服务端托管设置下发，步骤见插件 README 的 [Rolling out to the organization](plugins/tandem-plugin/README.md#rolling-out-to-the-organization)；claude.ai 云端的插件走组织插件，见[claude.ai 云端](#claudeai-云端)。下面几条路径都能强制安装，并且都会覆盖整个 Claude 组织，因为 Team 版没有用户组（2026-12-04 查阅）：

| 路径 | 适用账号 | 怎么做 | 效果 |
|---|---|---|---|
| 服务端托管设置（电脑上采用） | Team、Enterprise | Owner 在 claude.ai 后台 Organization settings > Claude Code > Managed settings 里写入 `extraKnownMarketplaces`、`enabledPlugins` 和 `pluginConfigs` | 用 claude.ai 账号登录的 Claude Code v2.1.285 或更高版本，下次启动时自动安装，员工关不掉 |
| claude.ai 组织插件（云端采用） | Team、Enterprise | 在 Organization settings > Plugins & skills 里同步插件仓库，设为 Required | 只支持 github.com 上的私有或内部仓库，所以同步公司私有仓库里的副本；云端会话、Cowork 和聊天的插件只从这里来；同步来的插件是 `tandem-plugin@synced` |
| 托管设置文件 / MDM | 所有账号（API 组织只能用这一条） | 每台电脑写入 `C:\Program Files\ClaudeCode\managed-settings.json`，或者通过 MDM 下发 | 和服务端托管设置一样；写入需要管理员权限，收到服务端托管设置的电脑不读它们 |

托管设置只负责装插件，还有两件事要配套解决，做法见[端侧层.md](docs/layers/端侧层.md#组织下发)：

- 运行环境：IT 给每台电脑预装 git（Claude Code 用 git 克隆插件市场），并配置 PyPI 和 Python 的镜像；uv 可以预装，没有时插件第一次开始会话时自己安装。
- 个人令牌：下发的插件没有令牌，会话开始时插件自动打开浏览器登录页，员工登录后插件拿到令牌，当场开始上报；登录页关掉了或要用用户码时，员工运行 `/tandem-login`。

### claude.ai 云端

结论：claude.ai 云端的会话也能用同一个插件上报，但认人只能靠账号 UUID，Cowork 有一种运行模式统计不到。依据是探测插件在 Team 组织里的实测，以及当天查阅的文档和 issue（2026-12-10）：

- 怎么区分：云端都有 `CLAUDE_CODE_REMOTE=true`。Claude Code 云端会话的 `CLAUDE_CODE_ENTRYPOINT` 是 `remote`，另有云端会话 ID；Cowork 和聊天是 `remote_cowork`，从聊天开始的会话 `CLAUDE_CODE_SESSION_ORIGIN` 是 `claude_ai_chat`。本机 Desktop 的 Code 标签页是 `claude-desktop`。
- 身份：云端有 `CLAUDE_CODE_ACCOUNT_UUID`、`CLAUDE_CODE_ORGANIZATION_UUID` 和 `CLAUDE_CODE_USER_EMAIL`，文档里都没有写。Desktop 的 Code 标签页本机会话里也有，账号 UUID 和云端相同。Desktop 和云端的登录都由宿主托管，`claude auth status` 在这两处都显示未登录。
- 插件：组织同步的插件在三处都会加载，hook 都会运行，数据目录是 `tandem-plugin-synced`。云端没有凭据库，uv 已经预装。
- 网络：Claude Code 云端会话按环境的网络设置放行，实测时连不上 Tandem。给环境加 network secret 后，这个主机就放行了，但代理会把请求原有的 `Authorization` 换成 secret 的值，插件带的 key 就没了，所以 Tandem 的地址只能加进网络设置的允许列表，不能加 secret。Cowork 和聊天能连上 Tandem，因为组织的出站允许列表里有 `*.mspbots.ai`（管理员确认），它们也不认 network secret。这个允许列表不管 Claude Code 云端会话：装了 0.13.2 的云端会话仍被代理拦下（`connect_rejected, HTTP 403`，2026-12-10 实测）。云端会话的网络按环境设置，在环境的 **Edit cloud environment** 里把 **Network access** 设为 **Limited** 并在 **Allowed domains** 里加上 Tandem 的地址；没有能推到每个成员环境的组织级允许列表，托管设置也加不了域名，组织 Owner 只能建一个这样设置的组织共享环境并设为默认（code.claude.com 的 cloud-environments 文档，2026-12-10 查阅）。
- 对话记录：Cowork 交给 hook 的是一份副本，放在 `/dev/shm` 下，里面有 token 用量，没有 effort；每行只有 `parentUuid`、`isSidechain`、`type`、`message`、`uuid`、`timestamp`、`sessionId`、`attachment`，没有 `promptId`、`cwd`、`entrypoint` 和版本号，所以 Cowork 的轮次没有仓库和文件夹标签。Stop 的输入里有 `model`、`effort.level` 和 `prompt_id`。
- 已知问题：Cowork 背后有两种运行模式，在 tool-server 模式下 hook 可能不运行，`transcript_path` 是空的，邮箱也没有（[anthropics/claude-code#107077](https://github.com/anthropics/claude-code/issues/107077)、[#113840](https://github.com/anthropics/claude-code/issues/113840)，都没有官方回复）。会话落在哪种模式由服务端决定，实测的会话都在有对话记录的那种。
- 开源做法：按人统计 Cowork 用量的开源看板走官方遥测，按 `user.account_uuid` 分人（如 StoreHero/claude-cowork-grafana-dashboard）；治理类插件读 `CLAUDE_CODE_USER_EMAIL`；signifly/claude-analytics 等 hook 插件只管 Claude Code，不记 Cowork。
- 组织设置：管理员可以关掉“云端 Cowork”，但聊天和 Cowork 合一后，聊天照样在云端运行代码，关掉也挡不住云端用量，还会停掉定时任务。所以不关，改为上报。
- 【需实测】Cowork 会话换了机器恢复以后，对话记录是否完整，轮次会不会重新编号；Cowork 里的工具名是否和内置工具一致；托管设置的 `pluginConfigs` 写给 `tandem-plugin@synced` 的值能否到达云端。

### 额度百分比

结论：不做。

- Team 席位拿不到官方数据：官方状态栏的 `rate_limits`（5 小时和 7 天的已用百分比）只提供给 Pro、Max、Ultra 个人订阅。
- Claudometer 的接口不可靠：它用的 `GET https://api.anthropic.com/api/oauth/usage` 是非公开接口，需要员工本人的 OAuth 令牌，而且有限流。
- 没有安全的取数方式：本方案没有桌面客户端，能拿到令牌的唯一办法是读取 Claude Code 存在本机的登录凭据，安全上不可取。
- API key 账号不适用：这类账号只有速率限制，没有额度可言。

## 术语

| 术语 | 含义 |
|---|---|
| 会话 | Claude Code 的一次会话，对应一个会话 ID |
| 轮 | 员工的一次提问，加上 Claude 对它的完整回答 |
| 统计通道 | 只含白名单字段的统计事件，发往 `/v1/events` |
| 内容通道 | 完整的对话 trace，经 `/lf/*` 转发到 Langfuse |
| 个人令牌 | 以 `tdm_` 开头，属于一个组织里的一名成员，由插件授权签发，插件用它上报 |
| 插件授权 | 插件换取个人令牌的 OAuth 2.0 授权：默认是授权码加 PKCE，浏览器登录后跳回本机回环地址；也可以用设备授权 |
| 登录地址 | 插件打开 `/authorize` 和 `/device` 的网站：`/tandem-login <登录地址>` 指定的，否则插件配置 `TANDEM_LOGIN_URL`，默认是 Tandem 自己；平台上配成上层应用的地址 |
| 设备授权 | 插件登录用的 OAuth 2.0 设备授权（RFC 8628）：插件拿到设备码和 8 位用户码，员工在确认页核对用户码后确认，插件再用设备码换取个人令牌；码 10 分钟内有效，设备码只能用一次 |
| 确认页 | 员工核对用户码、确认设备授权的网页：登录地址的 `/device` |
| web | 报表网站的界面，构建成静态文件，由 api 提供 |
| api | Tandem 的服务：插件和外部应用的接口、到 Langfuse 的转发、网站接口、web 的静态文件、定时任务 |
| 网关 | api 里接收插件和外部应用请求的部分：`/v1/*` 和 `/lf/*` |
| 游标 | 列表接口响应里的 `next_cursor`，取下一页时原样带回；只对同一组筛选、排序、搜索和条数有效 |
| 分面 | 列表接口按声明的字段返回的各取值数量，算某个字段时不应用它自己的筛选，给筛选下拉显示数量 |
| 组织 | 数据隔离的边界：单元、成员、用户组、项目、角色、授权、开关和统计都属于一个组织；可以记下外部应用里这个组织的 ID（外部 ID） |
| 用户 | 使用网站的人：经 OIDC 登录时用身份提供方验证过的小写邮箱标识，从外部应用进来时就是链接或 key 所属的成员；Tandem 不另建账号；一个邮箱可以是多个组织的成员 |
| 身份提供方 | 员工登录网站用的 OIDC 服务，部署时可以对接一个，不对接时网站只开放系统管理员登录；Tandem 只认它在 ID token 里验证过的邮箱。组织也可以用身份提供方通过 SCIM 同步成员和用户组 |
| 系统管理员 | 部署内置的唯一一个管理账号，用环境变量 `ADMIN_PASSWORD` 的密码登录：只有它能用系统区域，管理组织、系统级 API key 和上报排除，查看模型价格并按新价格重算；不是任何组织的成员，进入组织时模拟一名在职成员 |
| 模拟 | 系统管理员以某个组织的一名在职成员的身份使用网站：看到的、能做的和他一样，但不能替他创建凭据或行使他本人的权利；全程记入这个组织的审计 |
| 系统审计 | 系统区域里的审计：全部系统动作（系统管理员登录、模拟、组织的新建和修改、系统级 key、上报排除、按新价格重算、任务）和系统管理员做的一切；其中带着组织的记录，这个组织的审计里也有 |
| 外部应用 | 用 API key 调用 Tandem 的第三方系统，在它自己的仓库里 |
| 上层应用 | 员工进入 Tandem 的外部应用，如平台上的 `https://agent.mspbots.ai/apps/tandem`：持有系统级 key，员工在它那里登录后进入 Tandem，插件的登录地址也指向它 |
| API key | 外部应用和身份提供方调用 Tandem 用的密钥，分系统级、组织级、用户级，带注册表里的权限；记着签发它的 key（签发方）；和 Claude 的“API key 账号”、Langfuse 项目的 API key 无关 |
| 一次性登录链接 | 外部应用给一名员工创建的登录地址，只能用一次，60 秒内有效，打开后不用登录就进入他的组织 |
| 组织与权限 | api 里通用的组织和权限系统：单元、成员、用户组、项目、角色、授权、开关、标签和归属、API key、SCIM、审计 |
| 注册表 | 代码里声明权限、角色、范围类型、开关、标签和身份源的地方，是组织与权限唯一的扩展点 |
| 成员 | 组织里的一个人，用 Tandem 生成的成员 id 标识；另有邮箱、外部 ID、姓名、所在单元、经理、时区、账号类型、状态、来源；用户是在职成员才能进入这个组织 |
| 单元 | 组织里的一棵树，层级和叫法不限，部门、小组、事业部、地区都用单元表示；每个成员最多属于一个单元，没有时为未分配；人和接口用 slug 路径指代，如 `rd/platform` |
| 用户组 | 一组成员，只用于授权，不参与报表汇总；可以手动维护，也可以从身份提供方同步 |
| 项目 | 横跨单元的工作，如一个客户、一个产品、一个专项；轮次按标签归属到项目 |
| 主体 | 能拿到权限的一方：用户、用户组、API key |
| 权限 | 一个操作，写成 `<域>.<资源>.<动作>`，如 `tandem.reports.read`，在注册表里声明 |
| 角色 | 一组权限：预置的成员、查看者、维护者、管理员、对话审阅者，以及组织自定义的角色 |
| 授权 | 在一个范围上把一个角色授给一个用户或用户组，对范围的下级同样生效 |
| 范围 | 授权覆盖的对象：组织、某个单元及下级、某个项目，以及相对的本人、所在单元、汇报线 |
| 汇报线 | 经理链上有某人的全部成员 |
| 管理员 | 有管理员角色的人；在组织上有的是组织管理员，管理整个组织，包括角色、API key、SCIM 和审计 |
| 对话审阅者 | 被授予对话审阅者角色、能在网站上看对话的人；这个角色不包含在管理员里 |
| 开关 | 挂在组织、单元或项目上的服务端设置，取最近的节点；都没设时用注册表里的默认值 |
| 标签 | 业务记录上的键值，如轮次的仓库（repository）、文件夹（folder）和项目（project） |
| 归属 | 入库时按标签决定一轮属于哪个项目；都对不上时为未归属 |
| 上报排除 | 系统管理员设置的排除项：按仓库、文件夹、项目和成员邮箱的模式匹配，命中的统计和对话不再上报和入库 |
| 脱敏 | 插件上传对话前，在员工电脑上把规则认出的密码和密钥换成 `[REDACTED:<规则>]` |
| 来源 | 成员和用户组由谁维护：手动、外部应用、同步（SCIM） |
| SCIM | 身份提供方向 Tandem 同步成员和用户组的标准接口（RFC 7643、RFC 7644） |
| 估算费用 | token 数 × Langfuse 模型价格表里的单价（API 标价） |
| 运行位置 | 一轮在哪里运行：本机（电脑上的 Claude Code）或云端（claude.ai 上的 Claude Code 云端会话、Cowork 和聊天），看插件报的 `runtime` 标签，再按 `entrypoint`、`origin` 细分 |
| 账号 UUID | Claude Code 给出的 claude.ai 账号标识 `CLAUDE_CODE_ACCOUNT_UUID`；插件用个人令牌请求时带上它，它就关联到这把令牌的成员 |
| 云端 key | 带预置角色 `cloud` 的组织级 key，放在公司插件副本的 `TANDEM_KEY` 里；只能替已经关联了账号 UUID 的成员上报统计 |
| 沉默 | 以前经常有数据、最近突然没有，可能是插件出了问题 |

## 来源

- Claude Code（2026-11-30 查阅）：[hook](https://code.claude.com/docs/en/hooks) · [插件清单（userConfig、`CLAUDE_PLUGIN_DATA`、exec 形式）](https://code.claude.com/docs/en/plugins-reference) · [组织内管理插件](https://code.claude.com/docs/en/plugins/org) · [服务端托管设置](https://code.claude.com/docs/en/server-managed-settings) · [状态栏字段](https://code.claude.com/docs/en/statusline) · [费用和 `/usage`](https://code.claude.com/docs/en/costs) · [分析看板](https://code.claude.com/docs/en/analytics)
- claude.ai（2026-12-04 查阅）：[从仓库同步组织插件](https://claude.com/docs/plugins/org-sync) · [向全组织下发插件](https://claude.com/docs/plugins/org-rollout)
- Langfuse：[官方插件 Claude-Observability-Plugin](https://github.com/langfuse/Claude-Observability-Plugin)（v1.2.2，2026-10-26 的提交）· [权限](https://langfuse.com/docs/administration/rbac)（2026-11-30 查阅）· [公开 API](https://langfuse.com/docs/api-and-data-platform/features/public-api) · [v2 观测接口](https://langfuse.com/docs/api-and-data-platform/features/observations-api) · [OpenAPI](https://cloud.langfuse.com/generated/api/openapi.yml)（2026-12-01 查阅）
- 管理员登录和模拟（2026-12-03 查阅）：[Bifrost 设置认证](https://docs.getbifrost.ai/quickstart/gateway/setting-up-auth) · [GitLab 模拟用户](https://docs.gitlab.com/administration/admin_area/) · [GitLab 审计事件](https://docs.gitlab.com/administration/compliance/audit_event_reports/) · [Cal.com 模拟成员](https://cal.com/help/teams/impersonate-members)
- 列表接口（2026-12-03 查阅）：[AIP-132 List](https://google.aip.dev/132) · [AIP-158 分页](https://google.aip.dev/158) · [JSON:API 排序](https://jsonapi.org/format/#fetching-sorting) · [Stripe 分页](https://docs.stripe.com/api/pagination) · [GitHub REST 分页](https://docs.github.com/en/rest/using-the-rest-api/using-pagination-in-the-rest-api)
