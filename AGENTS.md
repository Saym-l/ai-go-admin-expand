# AGENTS.md

本文件为 AGENTS 在当前代码库中工作时提供指导。

## 技术栈

后端：Go1.27 + Gin + GORM + PostgreSQL
前端：Vue3 + Element Plus + TypeScript + Vite + Pinia + Axios

## 回答偏好

- 回复使用中文
- 遇到有多种实现方案时，列出选项让我选择，而不是直接选一种

## 关键约定

- **包名**：全小写、单数、无下划线（`handler`、`service`）
- **文件名**：全小写、下划线分隔（`user_service.go`）
- **只使用 GET 和 POST 请求方式**：大多数 CDN/全站加速 服务对 PUT、DELETE 兼容性差
- **GORM**：使用 `GORM` 的 `Generics API（gorm.G[Model](db)....）`，而不是 `Traditional API`，且在使用 `Generics API` 时，一般应直接使用全局 db 实例（`internal\infra\database\database.go` 中的 `DB` 可获取），调用操作方法时再传递合适的 ctx 即可
- **避免 stutter**：包名已经表达的含义，结构体 / 函数不要再重复，如 `admin.AdminService` 改用 `admin.Service`
- **仓储构造**：子仓储统一提供 `func NewXxxRepository(opts ...repository.Option) *XxxRepository`，将 `opts` 透传给 `repository.NewRepository`；`NewXxxRepository().WithDB(tx)` 与 `NewXxxRepository(repository.WithDB(tx))` 等价且都安全（每次都是新实例，后者无需覆写即可链式调用自定义方法）；严禁对已存在的共享实例（如路由 `init` 中注入服务的单例）调用 `.WithDB(...)`，该方法就地改写该实例的 db，事务结束后单例会指向已关闭的 tx
- **源代码文件**：统一采用 UTF-8（无 BOM）编码；换行符统一使用 LF（\n）；文件末尾保留一个空行，行尾禁止空白空格

## 测试与验证

- **后台默认账号**：`admin`，密码 `admin888`（种子数据预置，本地/dev/docker 环境通用）
- 验证需要登录的接口时直接用该账号走完整登录流程，不要再绕过鉴权构造 token

## 后端

### 分层结构

核心应用架构为：泛型驱动的四层架构模式（`internal/`），`handler`（控制器）→ `service`（业务逻辑）→ `repository`（数据访问）→ `model`（数据模型）。前三层均有泛型基类（对应目录的 `base.go` 文件），新增子模块时先嵌入再追加自定义方法。

### 配置自动加载

`internal/infra/config/config.go` 使用 viper，按以下顺序合并（后者覆盖前者）：

1. `config/*.yaml`（glob 全部 yaml，按文件名顺序 MergeInConfig）
2. 根目录 `.env.yaml`（若存在，覆盖上述配置；**已 gitignore，不入库**）
3. 环境变量（`AutomaticEnv`）

通过 `config.Get()` 取带读写锁的副本。`.env.yaml.example` 是环境配置模板；新增配置项需同步在 `Config` 结构体加字段。配置变更由 air 监听并自动重新编译。

### 路由自动注册

`internal/router/registry/registry.go` 维护 `Routes` 和 `AdminRoutes`。每个业务路由包在 `init()` 中调用 `registry.Register(...)` 或 `registry.RegisterAdmin(...)` 注册自己；`router/index.go` 通过**空白导入** `_ ".../router/admin"`、`_ ".../router/common"` 触发 `init`，`router.Setup(engine)` 遍历执行。新增路由模块后，记得在 `router/index.go` 加空白导入。

### 数据库迁移

迁移文件全部位于 `cmd/migrate/migration/`，遵循 golang-migrate 命名规范 `{版本号}_{名称}.up.sql` / `{版本号}_{名称}.down.sql`，由 `cmd/migrate/migrate.go` 中的 `//go:embed all:migration` 内嵌进二进制。

迁移按「集合」组织，**全部以目录归类**，所有集合共用一张版本表 `{prefix}schema_migrations`（表名带 `database.prefix`，与业务表前缀一致），以 `set_name` 列区分：
- `migration/main/*.sql` → 集合 `main`（`000001_admin` 对应 `internal/model/admin.go`，`000002_common` 对应 `internal/model/common.go`，种子数据单独迁移 `000003_seed`）
- `migration/{dir_name}/*.sql` → 集合 `{dir_name}`（目录名即集合名，可任意命名）

版本表结构为 `set_name / version / dirty / updated_at`；版本表读写由 `cmd/migrate/driver.go` 的 `setDriver` 覆盖（官方 postgres 驱动的 `SetVersion` 是 `TRUNCATE` 整表，无法多集合共享）。老库首次执行任意迁移命令时会自动升级结构：golang-migrate 默认的 `version` 单列主键表会被整表重建，原记录归入 `set_name='main'`。

`aigo migrate up` 默认按 `main → 各集合（字典序）` 顺序应用全部迁移，传 `--set=main|<dir_name>` 则只应用该集合；`status` / `version` 分集合展示；`down` / `force` **必须显式传 `--set=main|<dir_name>`**（缺少报错，避免误伤），`down --all` 回滚全部集合且与 `--set` 互斥；`create` 也可用 `--set` 指定目标集合，默认 `main`。

新增模型一般需创建对应的 up/down 迁移 SQL 文件，并按版本号递增命名；SQL 内以 `__PREFIX__` 作为表前缀占位符。

### 缓存（Cache）

`internal/infra/cache/` 定义字节级 `Driver` 接口（`Get`/`Set`/`Delete`/`GetDelete`）与全局单例 `Manager()`（互斥锁 + 关闭状态保护，依据 `cache.driver` 配置选驱动），驱动实现位于 `driver/`：`memory` 自研进程内存驱动（仅单实例，定期清理过期键并支持 `cache.memory.max_entries` LRU 上限且淘汰前优先清扫过期条目）、`redis` 基于 go-redis/v9（需 Redis 6.2+，`GetDelete` 依赖 GETDEL，启动期 Ping 探活）；二者均可经 `cache.Close()` 优雅释放资源。**Go 方法不能带类型参数**，因此泛型包装是包级函数：`cache.Get[T](ctx, key)` / `cache.Set[T](ctx, key, val, ttl)` / `cache.Delete` / `cache.GetDelete[T]`（原子一次性消费语义，用于验证码消费），内部 JSON 序列化并自动拼接 `cache.prefix` 前缀（`ttl<=0` 永不过期）。验证码数据存于缓存（键 `captcha:{uuid}`，TTL 自动过期），不再入库。新增配置项在 `config/cache.yaml` 与 `Config.Cache` 同步。

### 日志（slog）

`internal/infra/log/` 基于标准库 `log/slog`：`Init()`（须紧随 `config.Init` 调用）按 `config/log.yaml` 装配全局默认 logger（级别/格式/stdout+文件 lumberjack 切割双写），自定义 handler 在输出时自动从 context 提取 `request_id` 附加。**业务代码直接使用 slog 包级函数，无额外封装**：有 ctx 用 `slog.InfoContext(ctx, ...)`（自动携带 request_id，GORM 日志亦同），启动/停机等无 ctx 场景用 `slog.Info(...)`；组件日志统一加 `"component"` 属性（serve/worker/queue/task/gorm/admin_log）。格式留空自动（gin debug=text，release=json）；SQL 语句日志在 debug 级别输出，慢 SQL（>200ms）/执行错误不受级别限制；docker 部署经 `deploy/config.docker.yaml` 关闭文件双写纯走 stdout。CLI 交互输出（migrate 等）仍用 `fmt.Printf`，不走日志体系

### 定时任务

`internal/task/` 基于 robfig/cron/v3 封装调度器（`Manager()` 单例），`serve` 启动时随生命周期启动。要点：

- 任务两种定义方式：**代码定义**（`task.RegisterJob`，`internal/task/jobs/`）与**后台手动创建**（`crontabs` 表，`source` 列区分 `code`/`manual`）
- **代码管定义，后台管开关**：启动时代码任务 upsert 入库，title/handler/cron_expr/params/remark 以代码为准覆盖，`status` 仅首次插入取代码默认、此后后台开关持久有效；代码中移除定义后残留行自动禁用（保留行与日志）；`timeout` 作为运行参数也仅首次插入取代码默认，之后允许后台按任务覆盖；未配置/为 0 时继承 `cron.timeout` 全局秒级超时
- 防护：后台不可创建/改名为 code 同名任务、不可删除 code 任务；code 任务 update 时定义字段静默剔除（前端开关整行提交语义等价于仅更新 status/timeout）
- 热更新：后台增删改任务后即时增删调度 entry，无需重启；另有每分钟 resync 兜底跨实例变更收敛
- 多实例防重：执行前 `pg_try_advisory_lock`（key=任务 ID），不依赖 Redis；竞争失败会立即归还专用连接，避免连接池泄漏
- 执行记录落 `crontab_logs` 表，迁移集合为 `cron`（`cmd/migrate/migration/cron/`）；清理任务按批删除避免长事务
- 后台页面 `web/src/views/admin/routine/crontab/`（列表 + 表单弹窗 + 日志抽屉），菜单挂在「开发管理」（dev, id=44）目录下；注意菜单归属（pid）与权限节点/路由路径（仍为 `routine/crontab`）是解耦的两个维度

### Docker 部署

`Dockerfile` 多阶段构建两个 target：`app`（node 构建前端 → golang 静态编译 → alpine 运行时）与 `web`（nginx 服务前端产物 + 反代 API）。`docker compose up -d` 一键起全栈（postgres + redis + app + web）：

- app 启动命令自动先 `migrate up` 再 `serve`，首启自动建表 + 种子数据
- 配置走环境变量注入（viper replacer 支持嵌套 key 如 `DATABASE_WRITE_HOST`；切片用逗号分隔字符串如 `SERVER_TRUSTED_PROXIES`）
- nginx 反代 `/admin /common /static /ping` 到 app，前端 hash 路由全部回退 index.html
- `static/upload` 与 postgres 数据用命名 volume 持久化
- 前端构建需复制 `pnpm-workspace.yaml`（pnpm 11+ 的 `allowBuilds` 在此配置，不再读 package.json 的 `pnpm` 字段）

### 身份令牌（Token）

`internal/infra/token/token.go` 定义 `Driver` 接口与全局单例 `Manager()`（`sync.Once` 懒初始化，依据 `token.driver` 配置选驱动）。Token 入库前做 **SHA256**，校验/删除时同样哈希后比对；`token.Hash(raw)` 导出该哈希算法，会话标识等场景使用（哈希无法逆推原始令牌，可安全暴露给前端）。认证中间件 `middleware/admin_auth.go`：`AdminAuth`（管理员强制登录认证）、`AdminAuthOptional`（管理员可选登录认证），从 `Authorization: Bearer <token>` 提取，校验后注入 `AdminSession` 到 context。

令牌携带登录会话元数据（`ip` / `user_agent`，登录时写入，database 驱动对应 tokens 表两列，redis 驱动随 JSON 自动持久化），支撑在线会话管理：驱动接口含 `ListByUser`（redis 走用户 ZSet 索引 + pipeline 取本体，顺路清理过期残留成员；database 按未过期查询）与 `ListAll`（redis SCAN 遍历该类型全部用户索引键，database 按类型全量查询），`Service.DeleteHashed` 按哈希直接删除。

登录日志：`login_logs` 表记录每次登录尝试（验证码失败除外，属机器人噪音），写入时经 `pkg/util.ParseUserAgent` 解析浏览器/OS/设备快照；`AdminService.Login` 各结局（用户不存在/锁定/密码错误/禁用/成功）均埋点且写日志失败不影响登录主流程。页面 `routine/loginLog`，只读 + 删除。该解析函数由会话管理与登录日志共用

控制台 dashboard：`GET /admin/dashboard`（仅 `AdminAuth` 不设权限节点，登录后落地页）聚合真实数据——runtime 信息（goroutine/内存/运行时长）、DB 连接池、Redis 探活（复用 token 驱动 Ping）、业务计数（在线会话数/今日登录/管理员/启用中定时任务）、近 7 天登录趋势（login_logs 按日聚合，无数据日期补零）；各项独立容错，单项失败不影响整体。前端 `views/admin/dashboard.vue` 全为真实数据，无 mock会话模块位于 `routine/session`（前后端同名），是**全账号会话管理**：列表返回全部管理员账号的在线会话并富化 username/nickname，操作权限完全由权限节点控制（无归属校验，可踢任意会话含自己的）；因数据非单表直查，列表在 service 层内存完成筛选（仅支持列声明的 eq/ILIKE/BETWEEN 子集，大小写约定与通用服务一致）/排序（字段白名单）/分页，UA 在服务端经 mileusna/useragent 解析为浏览器/操作系统/设备类型

### 中间件

除认证中间件 `AdminAuth、AdminAuthOptional` 以外，额外提供了 `AdminPermission`（管理员权限校验中间件，无需验权的路由则无需使用此中间件，使用此中间件必须先使用 `AdminAuth`中间件）、`AdminLog`（管理员日志记录中间件，已为 `/admin` 分组路由统一注册）。请求链路中间件按序为：`RequestID`（注入/透传 `X-Request-Id`）→ `AccessLog`（访问日志，`log.access` 控制开关）→ `Recovery`（panic 堆栈入日志并返回统一 500 响应），三者注册于 CORS/Throttle 之前，故 `gin` 引擎用 `gin.New()` 而非 `gin.Default()`

### 统一响应

`internal/kit/httpx/response.go`：响应体 `{code, message, time, data}`，`code=0` 成功、`code=1` 失败（均 HTTP 200）。两种用法：函数式选项 `httpx.Success(c, httpx.WithData(x))` / 链式 `httpx.New(c).Code(...).Message(...).Send()`，日常使用函数式选项用法。

### 其他主要目录

- pkg 公共库代码（与项目无关，不依赖配置、数据库等基础设施的公共代码，甚至可被其他项目引用）
- static 静态服务根目录
- internal/dto 数据传输对象定义
- internal/infra 基础设施目录，含：配置加载、配置实例暴露、数据库连接与实例暴露、token 工具箱、上传工具箱、验证码等
- internal/kit 成套工具箱，可以依赖基础设施，需要成套以避免成为 common，含：httpx、urlx

## 前端（web/）

### 路径别名与入口

- `@/` → `src/`（tsconfig `paths` 与 vite `resolve.alias` 一致）。
- 入口 `src/main.ts`：注册 pinia（带 `pinia-plugin-persistedstate`）、router、element-plus、i18n、全局 icon。
- 路由用 **hash 模式**（`createWebHashHistory`）。

### 路由自动加载注册

`src/router/static.ts` 用 `import.meta.glob('./static/**/*.ts', { eager: true })` 自动收集 `src/router/static/` 下所有 `.ts` 默认导出（`RouteRecordRaw` 或 `RouteRecordRaw[]`）合并进 `staticRoutes`。`src/router/static/adminBase.ts` 定义后台基础路由 `/admin`。新增静态路由只需在该目录加文件。

### 状态管理（Pinia）

`src/stores/`：`config`（站点/语言/布局，持久化）、`adminInfo`（管理员信息含 token，持久化）、`menu`、`navTab`、`ref`。持久化 key 集中在 `src/stores/constant/cacheKey.ts`。

### 请求封装（`src/utils/request.ts`）

axios 实例 baseURL 取 `VITE_AXIOS_BASE_URL`。拦截器特性：

- **大小写转换**：请求 camelCase → snake_case，响应 snake_case → camelCase（`opts.convertCase === true` 时生效，默认关闭，FormData/URLSearchParams/Blob 不转）。
- **重复请求取消**：默认开启（`cancelDuplicate !== false`），按 method+url+params+data 生成 key，新请求 abort 旧请求。
- **loading**：`loading=true` 显示全屏 loading（计数式，支持并发）。
- **Bearer token**：自动从 `useAdminInfo().token` 注入 `Authorization`。
- 新增 API 请求函数放 `src/api/`，参考 `api/admin/index.ts`、`api/common.ts`。

### 输入组件

除了 `element plus` 组件库提供的输入组件外，我们自行封装了以下输入组件：

|输入组件名|来源/位置|绑定值类型/示例|
|----|----|----|
|省份区域选择器|`src\components\agInput\components\areaSelect.vue`|`'1,2,3'`|
|图标选择器|`src\components\agInput\components\iconSelect.vue`|`'el-close'`|
|远程下拉|`src\components\agInput\components\remoteSelect.vue`|单选: `1`，多选: `[1, 2, 3]`|
|文件上传|`src\components\agInput\components\agUpload.vue`|单文件上传: `'a.png'`，多文件上传: `['a.png', 'b.png']`|
|数组|`src\components\agInput\components\array.vue`|`[{key: '', value: ''}]`|
|富文本编辑器|`src\components\agInput\components\editor.vue`|`'内容'`|

额外提供了一个统一入口组件 `src\components\agInput\index.vue`，只传递 `type` 即可渲染对应输入组件（包括 25 总输入组件支持），虽然写法简洁，但可维护性有限（属性传递、插槽方面），只应在 `动态表单` 场景下使用；在使用我们自行封装的输入组件时，应总是导入对应输入组件后使用，如：

```vue
<template>
    <el-form-item label="分组" prop="group">
        <RemoteSelect
            field="name"
            v-model="formItems.group"
            remote-url="/admin/auth/group/list"
        />
    </el-form-item>
</template>

<script setup lang="ts">
import RemoteSelect from '@/components/agInput/components/remoteSelect.vue'
</script>
```

### 表格

`src/components/table/` 基于 Element Plus `el-table` 封装，与 `src\hooks\useTableManager.ts` hook 配合使用。

- **`index.vue`**：表格主体，遍历 `manager.table.column` 渲染列，支持 `slot` 自定义渲染
- **`header/index.vue`**：表头工具栏，支持刷新、编辑、删除、公共搜索、快速搜索、列显示等按钮
- **`header/comSearch.vue`**：公共搜索组件，支持多字段组合条件搜索
- **`types\table.d.ts`**：表格类型定义（表格列可用属性、各种操作前后钩子、公共搜索可用操作符号、表格表单数据等）
- **`index.ts`**：工具函数（`getCellValue` 取值、`getDefaultOptButtons` 默认操作按钮、`findIndexRow` 树形查找）
- **`cellRenderer/`**：单元格渲染器，一个文件等于一个渲染器，使用列配置的 `render` 属性指定渲染器（`buttons,color,customRender,customTemplate,datetime,icon,image,images,switch,tag,tags,url,slot`）

`useTableManager` 列配置（`column` 数组）关键属性：

| 属性 | 说明 |
|------|------|
| `prop` | 字段名，支持 `.` 嵌套（如 `user.nickname`） |
| `label` | 列标题 |
| `render` | 渲染器类型（`image`、`tag`、`switch`、`slot` 等） |
| `operator` | 搜索操作符（`eq`、`LIKE`、`ILIKE`、`BETWEEN`、`IN` 等） |
| `formatter` | 自定义格式化函数 |
| `quickSearch` | 是否参与快速搜索 |
| `showOverflowTooltip` | 超出显示 `tooltip` |

### 多语言

`src/lang/index.ts` 基于 `vue-i18n` + `yaml`，实现懒加载。

- 使用 `import.meta.glob` 批量加载 `lang/{lang}/**/*.yaml`，按文件路径自动构建嵌套的 `messages` 结构
- 调用 `setLang(lang)` 切换语言时动态加载对应语言包
- 页面中使用 `vue-i18n` 的 `useI18n()` 或 `$t()` 获取翻译文本
- 新增语言文件：在 `lang/{lang}/` 下创建 `.yaml` 文件，自动被 `glob` 识别加载

### 样式

`src/styles/` 使用 SCSS 管理样式，入口 `index.scss`。

- **`var.scss`**：CSS 变量定义（`--ag*` 前缀）
- **`element.scss`**：Element Plus 组件样式覆盖
- **`dark.scss`**：暗黑模式样式
- **`loading.scss`**：全局加载样式
- **`app.scss`**：应用基础样式

总是优先使用 element plus 的 `--el` 开头和框架自定义的 `--ag` 开头的 CSS 变量。

### 工具

`src/utils/` 存放通用工具函数。

- **`request.ts`**：axios 封装
- **`common.ts`**：通用工具（`fullURL` 资源地址拼接、`auth` 鉴权等）
- **`router.ts`**：路由工具（`handleAdminRoute` 动态路由注册、`openMenu` 菜单打开、菜单处理、权限节点组装）
- **`layout.ts`**：布局工具（`mainHeight` 计算内容区高度、`setNavTabsWidth` 设置导航标签宽度）
- **`storage.ts`**：本地存储封装（`localStorage` 和 `sessionStorage`）
- **`validate.ts`**：表单验证规则
- **`mask.ts`**：遮罩层控制
- **`random.ts`**：随机数生成
- **`horizontalScroll.ts`**：横向滚动辅助

### 布局和页面

布局文件位于 `src/layouts/`，页面文件位于 `src/views/`。

**后台布局**（`layouts/admin/`）：

- **`index.vue`**：布局入口，根据配置选择容器模式
- **`container/`**：5 种布局容器（`classic`、`default`、`double`、`leftSplit`、`streamline`），通过 `config.layout.mode` 切换
- **`components/menu/`**：菜单组件（`menuVertical`、`menuHorizontal`、`menuLeftSplit` 等）
- **`components/navBar/`**：导航栏组件，每种布局模式对应一个导航栏
- **`components/aside/`**：侧边栏，含工具栏（`menuSearch` 菜单搜索）
- **`router-view/main.vue`**：路由视图容器，支持多标签页、keepalive

**页面结构**：

- 每个功能模块一个目录，包含 `index.vue`（主页面）+ `dialogForm.vue`（弹窗表单）
- 页面使用 `useTableManager` + `TableHeader` + `Table` + `DialogForm` 组合模式
- 表格的 API 请求通过 `api/table.ts` 的 `TableManagerAPI` 类封装，传入控制器 `URL` 即可自动生成增删改查接口，请求自定义 API 时，可于 `src\api\` 合适位置建立请求函数后导入使用

### 队列（asynq）

- 封装在 `internal/infra/queue/`：泛型注册 `queue.Register[T](kind, handler)` 返回类型化入队句柄 `Job[T]`，业务方经 `Job[T].Enqueue(ctx, payload, opts...)` 入队（payload JSON 序列化）；重复注册/空 kind 直接 panic
- 任务实现在 `internal/infra/queue/jobs/`（如 `mail.go` 的 `MailSend`），由 serve/worker **空白导入**触发注册；新增任务只需在此加文件
- worker 双形态：serve 内嵌（`queue.worker.enabled` 控制，默认开）与独立 `./aigo worker` 命令；统一使用 `asynq.Server.Start`，进程信号只由应用层处理并优雅关闭，worker 启动时 Redis Ping fail-fast；多实例天然竞争消费无需分布式锁
- Redis 连接：顶层 `redis` 段为共用配置，`cache.redis`/`queue.redis`/`token.redis` 的零值字段逐字段继承顶层（无法覆盖回零值本身），非零字段显式覆盖；支持 `username`（ACL）与 `tls_enabled`（系统 CA 校验）；键树中的零值占位字段不可删（viper 环境变量覆盖依赖键存在）
- asynq 选项直接透出（`asynq.MaxRetry/ProcessIn/Queue/Unique` 等），默认 `MaxRetry` 取 `queue.retry` 配置、用户传入可覆盖；参数类错误用 `fmt.Errorf("...: %w", asynq.SkipRetry)` 跳过重试直入 archive
- **职责划分**：cron（task 包）管调度时机、queue 管异步执行，asynq 自带 Scheduler 不启用避免双语义
- 监控：asynqmon 内嵌挂载 `/admin/queue/mon/`（`internal/router/admin/queue/mon.go`），SPA 无法携带 Authorization 头，鉴权经 `POST /admin/queue/mon-session` 签发专用短期 `HttpOnly + SameSite=Strict` Cookie（HTTPS 下自动 `Secure`，存 `cache` 并联动主登录令牌状态），`cookieAuth` 同时强制校验 `queue-mon` RBAC 权限与写操作同源 CSRF；引导页仅用于调用 `/mon-session` 换取 Cookie 后重载，主登录令牌不入 Cookie
- asynqmon v0.7.2 与 asynq v0.26 编译与运行时数据均兼容（已实测）；asynq 部分 Lua 脚本不兼容 Redis Cluster
- **界面汉化**：asynqmon 无多语言机制，`mon.go` 的 `localizeHTML` 拦截页面响应在 `</head>` 前内联注入 `zh_cn.js`（go:embed），浏览器端 MutationObserver 替换可见文本（不触碰 JS 逻辑，静态资源/API 直通）。要点：JSX 插值复合句在 DOM 中是同级多文本节点，需元素级整体匹配（译文写入首个文本节点、清空其余——**不可增删节点**，否则破坏 React 节点引用）；词条（exact）与参数化规则（regex）按 asynqmon v0.7.2 整理，升级 asynqmon 后需用浏览器逐页核对
- vite dev server 已配 `/admin /common /static /ping` 代理（target 取 `VITE_AXIOS_BASE_URL`，shell env 优先于 .env），dev 下 iframe 内嵌页面可同源到达后端

### 令牌 Redis 驱动

- `token.driver` 框架默认 `redis`（`database` 为无 Redis 极简部署的退路）；redis 驱动支持 `token.prefix` 独立前缀（默认 `aigo:token:`），令牌 TTL 即剩余有效期、到期自动失效（`ClearExpired` 空操作），`<prefix><sha256>` 本体 + `<prefix>idx:<type>:<uid>` 用户 ZSet 索引（单次 Lua 原子写入并自动修剪已过期成员，TTL 只增不减，服务于按用户清理/强制下线）
- `model.Token.Token` 的 json tag 为 `-` 不参与序列化，redis 驱动 Get 时按存储键回填
- 本地开发 Redis 来源：`docker compose up -d redis`（compose 已映射 127.0.0.1:6379，仅绑回环）
- docker 部署配置分层：嵌入 `config/*.yaml`（框架默认）< `deploy/config.docker.yaml`（入库的容器特化结构配置，经 `CONFIG_FILE` env 加载并**替代** `.env.yaml` 层）< compose `environment`（数据库凭据等跟随 `POSTGRES_*` shell 变量插值的部署机密）。调整 docker 环境配置优先改 `deploy/config.docker.yaml`，勿加 compose env；`CONFIG_FILE` 显式指向的文件不存在时应用启动报错（fail-fast），本地开发无 CONFIG_FILE 仍读 `.env.yaml` 不受影响

### 邮件（infra/mail）

- `internal/infra/mail/mail.go` 基于标准库 `net/smtp` + `crypto/tls`（TLS 1.2+）实现，全程响应 `ctx` 取消与读写超时；`Send` 实时读取数据库系统配置 `mail` 分组，`SendWithConfig` 供后台「发送测试邮件」复用；配置或邮箱地址非法返回 `ErrInvalidConfig`/`ErrInvalidAddress`（队列任务遇之直接 `SkipRetry`）
