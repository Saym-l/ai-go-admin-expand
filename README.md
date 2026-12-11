# AI GO ADMIN（工程增强版）

基于 [ai-go-admin](https://github.com/ai-go-hub/ai-go-admin) 的二次开发版本，在保留原版 `CRUD 代码生成` 与 `RBAC 权限` 能力之上，补齐生产部署所需的工程化基建：**缓存抽象、定时任务、异步队列、分层配置体系与 Docker 一键部署**。

技术栈：Golang + Gin + GORM + PostgreSQL + Redis / Vue3 + TypeScript + Vite + Pinia + Element Plus

## 本版增强特性

**🗄️ 缓存抽象层**

- 内存 / Redis 双驱动可切换，泛型 API（`cache.Get[T]` / `cache.Set[T]`），key 自动前缀；内存驱动支持 LRU 容量上限
- 验证码存储已从数据库迁移至缓存，原子一次性消费语义
- 多实例部署必须 Redis 驱动，单实例本地开发用内存驱动零依赖

**⏰ 定时任务**

- 支持**代码定义**（启动自动同步入库，定义字段代码说了算、启停状态后台说了算）与**后台创建**双模式
- 秒级 cron 表达式、热更新无需重启、立即执行、执行日志落库、跨实例 advisory lock 防重复执行；支持全局/单任务执行超时与优雅停止
- 后台可视化管理（开发管理 → 定时任务）

**📬 异步队列（asynq / Redis）**

- 类型安全注册：`queue.Register[T](kind, handler)` 返回入队句柄，payload 编译期检查
- serve 内嵌 worker（可关）与 `./aigo worker` 独立进程双形态，多实例天然竞争消费
- 内置失败重试（指数退避）与死信 archive；后台内嵌 asynqmon 监控面板（开发管理 → 队列监控）；worker 启动 Redis 探活并支持应用统一优雅退出
- 与定时任务职责互补：cron 管「什么时候跑」，队列管「异步重活」

**🔐 令牌存储**

- 默认 Redis 驱动：TTL 即有效期、到期自动失效，多实例部署开箱即用
- 无 Redis 的极简部署可回退 database 驱动

**🐳 容器化部署**

- `docker compose up -d` 一键拉起 PostgreSQL 19 + Redis 8 + 后端 + 前端（nginx）全栈
- 首次启动自动应用数据库迁移
- 配置分层清晰（见下文），结构配置入库、凭据不入库

## 快速开始

### 方式一：Docker 部署（推荐体验）

```bash
docker compose up -d
```

浏览器访问 [localhost:8080](http://localhost:8080)（`WEB_PORT` 环境变量可改端口），后台账号 `admin`，密码 `admin888`。

数据库凭据可通过 shell 环境变量覆盖：`POSTGRES_USER` / `POSTGRES_PASSWORD` / `POSTGRES_DB`。

### 方式二：本地开发

**1. 准备依赖服务**

PostgreSQL 自行准备，Redis 可用 compose 单独启动（已映射 `127.0.0.1:6379`）：

```bash
docker compose up -d redis
```

**2. 配置**

复制 `.env.yaml.example` 为 `.env.yaml`，填写数据库连接信息。

> 无 Redis 的极简单实例部署：于 `.env.yaml` 设置 `token.driver: database` 并将 `queue.worker.enabled` 设为 `false`。

**3. 启动后端**

```bash
go mod tidy
go run cmd/main.go migrate up   # 应用数据库迁移

go install github.com/air-verse/air@latest   # 热重载工具（可选）
air                       # 或: go run cmd/main.go serve
```

**4. 启动前端**

```bash
cd web
pnpm i
pnpm dev
```

浏览器访问 [localhost:1818](http://localhost:1818/#/)，后台账号 `admin`，密码 `admin888`。

## 配置体系

三层覆盖，后者优先：

```
config/*.yaml（框架默认，嵌入二进制，入库）
  ↓
.env.yaml（本地开发，gitignored）或 CONFIG_FILE 指定文件（docker 部署为 deploy/config.docker.yaml）
  ↓
环境变量（最高优先级，嵌套键以 _ 连接，如 DATABASE_WRITE_HOST）
```

要点：

- **Redis 连接继承**：顶层 `redis` 段为共用配置，`cache.redis` / `queue.redis` / `token.redis` 的零值字段逐字段继承顶层，非零字段视为显式覆盖；支持 Redis ACL 用户名与 TLS（系统 CA 校验）
- **docker 部署**：`deploy/config.docker.yaml` 入库维护容器特化结构配置（volume 挂载，改后 `docker compose restart app` 生效）；数据库凭据等敏感项由 compose 经 shell 变量插值注入，不入库
- **CONFIG_FILE**：显式指定的配置文件必须存在，否则启动报错（fail-fast）

## 常用命令

```bash
go run cmd/main.go serve          # 启动 API 服务（内嵌队列 worker）
go run cmd/main.go worker         # 独立队列消费者进程
go run cmd/main.go migrate up     # 应用全部迁移
go run cmd/main.go migrate status # 分集合查看迁移状态
```

## 原版能力

- **CRUD 代码生成**：图形化拖拽生成增删改查代码，支持从零 / 从已有表 / 从 AI 设计表开始，25 种表单组件，行级拖拽排序、关联表、权限控制
- **RBAC 权限**：可视化权限管理，动态注册路由、菜单、页面、权限节点，无限父子级分组
- 管理员日志 / 系统配置（含 SMTP 邮件）/ 附件管理 / 个人资料等

原版文档与演示：[官网](https://www.ai-go-hub.com/) | [在线演示](https://demo.ai-go-hub.com/)

## 目录结构

```
cmd/             # 命令入口：serve / worker / migrate
config/          # 框架默认配置（嵌入二进制）
deploy/          # nginx 配置与 docker 专用配置
docker-compose.yml / Dockerfile
internal/
  infra/         # 基础设施：config / database / cache / queue / token / mail / captcha / upload ...
  handler|service|repository|model/   # 泛型驱动四层架构
  router/        # 路由自动注册
  task/          # 定时任务调度器与内置任务
web/             # 前端（Vue3，干净独立）
```

## 版权信息

本衍生作品遵循原项目 `Apache2.0` 协议，原项目仓库：

- GitHub: https://github.com/ai-go-hub/ai-go-admin
- Gitee: https://gitee.com/ai-go-hub/ai-go-admin

原项目 LICENSE 文件保留于本仓库根目录。
