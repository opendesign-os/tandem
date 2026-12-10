# 部署

按 Dokploy v0.31.8 的界面写，2026-12-04 查阅。

## 准备

1. 本机：生成 `AUTH_SECRET` 和 `ADMIN_PASSWORD`，各执行一次。

   ```bash
   openssl rand -base64 48
   ```

   Windows PowerShell：

   ```powershell
   $b = New-Object byte[] 48; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [Convert]::ToBase64String($b)
   ```

2. 数据库（有旧版 Tandem 的 schema 时才需要，旧数据会清空）：

   ```bash
   psql "postgres://<用户名>:<密码>@<主机>:<端口>/<库名>" -c "DROP SCHEMA tandem CASCADE;"
   ```

3. 数据库：建 schema，给账号设默认 `search_path`（二选一）。没装 psql 时把 `psql` 换成 `docker run --rm postgres:16 psql`。

   a. Tandem 的账号自己建：

   ```bash
   psql "postgres://<用户名>:<密码>@<主机>:<端口>/<库名>" -c "CREATE SCHEMA tandem;" -c "ALTER ROLE <用户名> IN DATABASE <库名> SET search_path = tandem;" -c "ALTER ROLE <用户名> IN DATABASE <库名> SET plan_cache_mode = force_custom_plan;"
   ```

   b. 管理员建：

   ```bash
   psql "postgres://<管理员>:<密码>@<主机>:<端口>/<库名>" -c "CREATE SCHEMA tandem;" -c "GRANT USAGE, CREATE ON SCHEMA tandem TO <用户名>;" -c "CREATE EXTENSION IF NOT EXISTS ltree SCHEMA tandem;" -c "ALTER ROLE <用户名> IN DATABASE <库名> SET search_path = tandem;" -c "ALTER ROLE <用户名> IN DATABASE <库名> SET plan_cache_mode = force_custom_plan;"
   ```

4. 数据库：用 Tandem 的账号验证，应输出 `tandem` 和 `t`。

   ```bash
   psql "postgres://<用户名>:<密码>@<主机>:<端口>/<库名>" -c "SHOW search_path;" -c "SELECT has_schema_privilege('tandem', 'CREATE');"
   ```

## 在 Dokploy 上部署

5. Dokploy → Projects → Create Project：

   | 字段 | 值 |
   |---|---|
   | Name | `tandem` |

6. 项目 → Create Service → Application → Create：

   | 字段 | 值 |
   |---|---|
   | Name | `tandem` |
   | App Name | 默认（后面命令里的 `<App Name>`） |

7. 应用 → General → Provider → Git → Save：

   | 字段 | 值 |
   |---|---|
   | Repository URL | `https://github.com/opendesign-os/tandem.git` |
   | Branch | `main` |
   | Build Path | `/` |
   | Watch Paths | 逐条 Add：`apps/**`、`packages/**`、`package.json`、`pnpm-lock.yaml`、`pnpm-workspace.yaml`、`tsconfig.base.json` |
   | Enable Submodules | 关 |

8. 应用 → General → Build Type → Save：

   | 字段 | 值 |
   |---|---|
   | Build Type | Dockerfile |
   | Docker File | `apps/api/Dockerfile` |
   | Docker Context Path | `.` |
   | Docker Build Stage | 留空 |

   【需实测】构建要 BuildKit；日志报 `the --mount option requires BuildKit` 时，改在别处构建镜像推到镜像仓库，Provider 用 Docker。

9. 应用 → General → Deploy Settings：

   | 字段 | 值 |
   |---|---|
   | Autodeploy | 开 |
   | Clean Cache | 关 |

10. 应用 → Environment → Environment Settings → Save：

    | 变量 | 值 |
    |---|---|
    | `BASE_URL` | `https://tandem.mspbots.ai` |
    | `DATABASE_URL` | `postgres://<用户名>:<密码>@<主机>:<端口>/<库名>?search_path=tandem`（数据库管理员提供；密码的特殊字符做 URL 编码，要 SSL 时接 `&sslmode=require`） |
    | `AUTH_SECRET` | 第 1 步的输出 |
    | `ADMIN_PASSWORD` | 第 1 步的输出 |
    | `LANGFUSE_BASE_URL` | Langfuse 地址（SRE 提供） |
    | `LANGFUSE_PUBLIC_KEY` | `pk-lf-…`（SRE 提供） |
    | `LANGFUSE_SECRET_KEY` | `sk-lf-…`（SRE 提供） |
    | `TZ` | `Asia/Shanghai` |
    | `OIDC_ISSUER`、`OIDC_CLIENT_ID`、`OIDC_CLIENT_SECRET` | 不填（开放成员直接登录时三个都填，见第 26 步） |

11. 应用 → Environment → Build-time Arguments（构建节点在国内才需要）：

    ```
    GOPROXY=https://goproxy.cn,direct
    npm_config_registry=https://registry.npmmirror.com
    ```

12. 应用 → Environment → Create Environment File：关。

13. 应用 → Domains → Add Domain → Create：

    | 字段 | 值 |
    |---|---|
    | Host | `tandem.mspbots.ai` |
    | Path | `/` |
    | Internal Path | 留空 |
    | Strip Path | 关 |
    | Container Port | `39300` |
    | Custom Entrypoint | 关 |
    | HTTPS | 关 |
    | Middlewares | 留空 |

14. 应用 → Advanced → Cluster Settings → Swarm Settings → Health Check：不填，镜像自带。填过的点 Clear → Save Health Check，下次 Deploy 生效。

15. 镜像分发（生产集群有多个节点，必须做，二选一）：

    a. Dokploy → Settings → Registry → Add Registry → Test Registry → Create：

    | 字段 | 值 |
    |---|---|
    | Registry Name | 任意 |
    | Username、Password | 镜像仓库的账号（运维提供） |
    | Image Prefix | 仓库的命名空间（运维提供） |
    | Registry URL | 仓库主机名，如 `ghcr.io`（运维提供） |
    | Server | 留空 |

    再到 应用 → Advanced → Cluster Settings → Select a registry：选上面的仓库 → Save。【需实测】Registry URL 带不带 `https://` 以 Test Registry 通过为准。

    b. Dokploy 所在服务器执行，记下 ID 后带 `*` 那行的 HOSTNAME：

    ```bash
    docker node ls
    ```

    再到 应用 → Advanced → Cluster Settings → Swarm Settings → Placement → Add Constraint：`node.hostname==<HOSTNAME>` → Save Placement。

16. 应用 → General → Deploy。Logs 里出现 `"msg":"api started"` 即启动成功。

17. 自动部署（二选一）：

    a. 应用 → Deployments：复制 Webhook URL。GitHub → `opendesign-os/tandem` → Settings → Webhooks → Add webhook：

    | 字段 | 值 |
    |---|---|
    | Payload URL | 上面的 Webhook URL |
    | Content type | `application/json` |
    | Secret | 留空 |
    | Which events would you like to trigger this webhook? | Just the push event |
    | Active | 勾选 |

    【需实测】GitHub 一侧的填法按 Dokploy 源码，官方文档没写。

    b. Dokploy → Settings → Git → Github：Organization? 开，Organization name 填 `opendesign-os` → Create GitHub App → Install → Only select repositories：`tandem` → Install & Authorize。再到 应用 → General → Provider → Github → Save：

    | 字段 | 值 |
    |---|---|
    | Github Account | 上面的 App |
    | Repository | `tandem` |
    | Branch | `main` |
    | Build Path | `/` |
    | Trigger Type | On Push |

18. 私有仓库（仓库改成私有时才需要）：Dokploy → Settings → SSH Keys → Create SSH Key（Ed25519）→ 复制公钥；GitHub → 仓库 → Settings → Deploy keys → Add deploy key（不勾 Allow write access）→ Add key；应用 → General → Provider → Git：Repository URL 改成 `git@github.com:opendesign-os/tandem.git`，SSH Key 选它 → Save。

19. 域名入口：`tandem.mspbots.ai` 转到 Dokploy 主节点的 80（运维配置，见[基础设施层.md](docs/layers/基础设施层.md#部署环境的反向代理)）。

## 检查

20. Dokploy 主节点：应返回 `"status":"ok"`。

    ```bash
    curl -s -H "Host: tandem.mspbots.ai" http://127.0.0.1/healthz
    ```

21. 本机：应返回 `"status":"ok"`。Windows PowerShell 写 `curl.exe`。

    ```bash
    curl https://tandem.mspbots.ai/healthz
    ```

## 首次部署后

22. `https://tandem.mspbots.ai/login` → 系统管理员 → 系统管理员密码：`ADMIN_PASSWORD`（第 1 步）→ 以系统管理员登录。

23. 系统 → API key → 新建 API key → 创建，复制 key 交给平台（只显示一次）：

    | 字段 | 值 |
    |---|---|
    | 名称 | `entry` |
    | 有效期（天） | 留空 |
    | 权限 | `system.organizations.write`、`system.members.write`、`system.members.read`、`system.keys.write`、`system.conversations.read` |

24. 或者用命令行建第 23 步的 key（运行 api 的节点）。多节点时先在 Dokploy 所在服务器查节点：

    ```bash
    docker service ps <App Name> --filter desired-state=running --format "{{.Node}}"
    ```

    在那个节点上：

    ```bash
    docker ps --filter "name=<App Name>" --format "{{.Names}}"
    docker exec <上一条输出的容器名> /api keys create --name entry --permissions system.organizations.write,system.members.write,system.members.read,system.keys.write,system.conversations.read
    ```

25. 插件：在 claude.ai 的托管设置里下发给组织，步骤见插件 README 的 [Rolling out to the organization](plugins/tandem-plugin/README.md#rolling-out-to-the-organization)，成员首次使用见 [First use](plugins/tandem-plugin/README.md#first-use)，发新版见 [Releasing](plugins/tandem-plugin/README.md#releasing)。其中的配置：

    | 配置 | 值 |
    |---|---|
    | `TANDEM_LOGIN_URL` | `https://agent.mspbots.ai/apps/tandem` |
    | `TANDEM_URL` | 不填（插件默认 `https://tandem.mspbots.ai`） |

    claude.ai 上的 Claude Code 云端会话、Cowork 和聊天不读托管设置，另外这样下发（说明见[端侧层.md](docs/layers/端侧层.md#claudeai-上的插件)）：

    1. 以组织管理员进入组织 → 管理后台 → API key → 新建组织级 key，角色只选“claude.ai 上报”（`cloud`），有效期留空（不过期）→ 复制 key（只显示一次）。
    2. 在公司私有插件仓库 MSPbotsAI-plugins-official 里，把 `plugins/tandem-plugin/.claude-plugin/plugin.json` 的 `TANDEM_KEY` 默认值填成这把 key，提高插件版本号后合并到 `main`。仓库要保持私有，key 不能放进公开的 Tandem 仓库。
    3. claude.ai → Organization settings → Plugins & skills：同步这个私有仓库，启用 `tandem-plugin`，设为 Required。
    4. Claude Code 云端会话：网络按环境设置，组织的出站允许列表管不到。每个员工在 claude.ai/code 的环境选择里，鼠标移到自己的云端环境上点设置图标 → **Edit cloud environment** → **Network access** 选 **Limited**，**Allowed domains** 加一行 `tandem.mspbots.ai`，保持 **Allow package managers** 勾选 → **Save changes**。不要给它加 network secret，代理会用 secret 换掉插件带的 key。Owner 可以在 claude.ai/admin-settings 的 **Cloud environments** 建一个这样设置的组织共享环境，再在 claude.ai/admin-settings/claude-code 设为默认环境；员工自己建的环境仍要各自加。Cowork 和聊天走组织的出站允许列表，`*.mspbots.ai` 已在里面。
    5. 员工在电脑上 Desktop 的 Code 标签页登录过插件就自动关联了 claude.ai 账号；只用 claude.ai 的员工在聊天里运行一次 `/tandem-login`。
    6. 换 key 时（有人员变动或怀疑泄露）重复第 1、2 步，插件同步到 claude.ai 后再在管理后台吊销旧 key。

26. OIDC 登录（开放成员直接登录时才需要）：身份提供方登记 Web 应用，回调地址 `https://tandem.mspbots.ai/api/auth/callback`，scope `openid email profile`；应用 → Environment 加 `OIDC_ISSUER`、`OIDC_CLIENT_ID`、`OIDC_CLIENT_SECRET`（身份提供方提供）→ Save → General → Deploy。

27. 模型价格（缺价格时）：常见的 Claude 模型也没有价格时，先请 SRE 看 Langfuse worker 的启动日志：worker 早于 Langfuse 的数据库迁移完成启动时，导入内置价格会失败（日志里是 `Error upserting default model prices`，Langfuse 4.91.0，2026-12-05 实测），重启 worker 后导入，Tandem 10 分钟内自动补上费用。确实缺价格的模型：Langfuse → 项目 → Settings → Models：新增模型，match pattern 匹配“系统 → 模型价格”页上列出的模型 ID，填价格；Tandem 10 分钟内同步价格表，自动补上这些模型之前没有费用的用量，不用重算。改了已有模型的价格、要用于已入库的数据时：10 分钟后 Tandem → 系统 → 模型价格 → 按新价格重算 → 选开始和结束日期。

## 更新

28. 推送到 `main`：自动部署；没开自动部署时 应用 → General → Deploy。

29. 改了环境变量：应用 → Environment → Save → General → Deploy。

## 本机一键启动

30. 仓库根目录：`apps/api/.env.example` 复制成 `apps/api/.env`，填第 10 步的变量（`BASE_URL=http://localhost:39300`，连本机服务时主机写 `host.docker.internal`）。

31. 仓库根目录启动（PowerShell，不在国内时去掉前两个 `$env:`）：

    ```powershell
    $env:GOPROXY='https://goproxy.cn,direct'; $env:npm_config_registry='https://registry.npmmirror.com'; docker compose -f deploy/compose.yaml up -d --build
    ```

    停止：

    ```powershell
    docker compose -f deploy/compose.yaml down
    ```

## 常见报错

| 报错 | 处理 |
|---|---|
| `create version table "goose_db_version": permission denied for schema public` | 做第 3、4 步，再 Deploy |
| `unsupported startup parameter: search_path` | 直接连 Postgres，不经 PgBouncer；做第 3 步 |
| `no schema has been selected to create in` | 做第 3 步 |
| `permission denied for schema tandem` | 管理员执行 `GRANT USAGE, CREATE ON SCHEMA tandem TO <用户名>;` |
| `permission denied to create extension "ltree"` | 管理员执行 `CREATE EXTENSION IF NOT EXISTS ltree SCHEMA tandem;` |
| `type "ltree" does not exist` | 第 3 步和 `DATABASE_URL` 里的 `search_path` 都改成 `tandem,public` |
| `prepared statement ... already exists` | 直接连 Postgres，或 PgBouncer 改成会话模式 |
| `pull access denied for tandem-xxxx` | 做第 15 步 |
| 502 `Bad Gateway`，任务反复重启 | 主节点执行 `docker service inspect <App Name> --format '{{json .Spec.TaskTemplate.ContainerSpec.Healthcheck}}'`，不是 `null` 就做第 14 步再 Deploy；急用时执行 `docker service update --no-healthcheck <App Name>` |
| `404 page not found` | 核对第 13 步的 Host |
| Logs 列出缺的或格式不对的变量 | 核对第 10 步 |
| 对话打不开，日志里是 `The observations v2 API is only available in a Langfuse v4 write mode` | 请 SRE 把 Langfuse 的 `LANGFUSE_MIGRATION_V4_WRITE_MODE` 去掉或改成 `dual`，要看之前的对话时开历史回填，见[基础设施层.md](docs/layers/基础设施层.md)；`/healthz` 不检查这一项 |
| `/healthz` 返回 503 | `db` 是 `error` 时核对 `DATABASE_URL`；`langfuse` 是 `error` 时核对 `LANGFUSE_*` |
