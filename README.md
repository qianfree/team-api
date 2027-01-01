<div align="center">

# Team-API

**面向团队与企业的大模型 API 网关**

不只是"转发 + 计费"：组织多成员协作、项目成本隔离、资金零超扣、全链路排障、AI 内容审计、AI 生成渠道插件——为团队用 AI 而生。

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go)](https://go.dev/)
[![GoFrame](https://img.shields.io/badge/GoFrame-v2.10-blue?style=flat-square)](https://goframe.org/)
[![Vue](https://img.shields.io/badge/Vue-3-4FC08D?style=flat-square&logo=vue.js)](https://vuejs.org/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-15-336791?style=flat-square&logo=postgresql)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/Redis-7-DC382D?style=flat-square&logo=redis)](https://redis.io/)
[![License](https://img.shields.io/badge/License-AGPL_v3-blue?style=flat-square)](LICENSE)

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/banner.webp">
  <img src="docs/assets/banner-animated.webp" alt="Team-API：让团队更好地管理和使用 AI 资源。组织与项目核算、三层额度零超扣、按能力智能调度、全链路调试、AI 内容审计、AI 生成渠道插件" width="800">
</picture>

</div>

---

## 核心特色

### 🏢 组织与协作

- **多组织架构，成员 RAM 账号登录**
  每个用户都可以创建自己的组织，邀请成员加入。成员使用 `用户名@组织代码` 形式的 RAM 子账号登录，只看得到自己的 Key 与用量，组织负责人统揽全局——团队共用一个账户，账目却人人清楚。

- **项目空间，成本按项目独立核算**
  为不同项目开辟独立空间，Key、用量、费用都归属到项目。每个项目可单独设置预算上限，哪个项目花了多少钱一目了然，超出预算自动拦截，不会让一个项目拖垮整个组织的账户。

- **后台团队协同，按角色精细授权**
  管理后台支持自定义角色与权限点，运营、售后、财务各配各的权限：售后看得到工单看不到财务报表，财务对得了账改不了渠道。权限 + 数据范围双重约束，人员再多也不担心越权与数据泄露。

### 💰 资金安全

- **三层额度，层层把关**
  `组织钱包 → 成员额度 / 项目预算 → API Key 额度`，每一层都是独立的控制线，可以给成员限额、给项目限预算、给单个 Key 限额度，任何一层触顶即停止服务。

- **Redis 原子扣费，拒绝超额**
  请求发出前先在 Redis 中原子冻结预估费用，完成后按实际用量结算、多退少补，结算全程幂等。即便高并发同时打满，也不会出现"余额已经为负还在放行"的超扣情况；Redis 不可用时宁可拒绝也不裸奔放行。

### 🔍 运维与排障

- **强大的渠道调试，链路每一环都看得见**
  对渠道开启调试后，平台会完整捕捉一次请求经过的每个环节：客户端原始请求 → 协议转换后的上游请求 → 上游原始响应 → 返回给客户端的最终响应。"到底是客户端、网关还是上游的问题"不再靠猜，一眼定位。

- **模型能力配置，把请求交给最合适的渠道**
  同一个模型在不同渠道的能力往往不同：支持的分辨率、视频时长、画面比例、是否带音频、能否传参考图、是否支持原生 Responses 协议……平台支持在「渠道 × 模型」维度逐项声明能力，调度时自动筛出真正满足本次请求要求的渠道，充分发挥每个渠道的能力，避免把请求发到"不支持"的渠道上白白失败。配合健康评分、模型级熔断与自动故障转移，单个模型出问题不会连累整个渠道。

### 🛡️ 安全与合规

- **AI 内容审计**
  可接入本地部署的大模型，自动抽样分析用户的对话内容，识别钓鱼、诈骗、恶意代码、违法内容、越狱绕过等违规生成行为，同时发现凭证、源代码、个人隐私、内部文档等敏感数据外泄风险，按严重程度输出审计报告与证据。使用本地模型时审计数据无需出内网，合规与隐私兼顾。

### 🧩 扩展与适配

- **AI 生成渠道插件，0day 适配新模型**
  上游出了新接口？把它的 API 文档交给内置 AI 助手，即可自动生成对接插件，在线调试后一键激活，支持多版本管理与回滚，**无需改代码、无需停机发版**，新模型发布当天即可开放给用户使用。

- **多协议互通，任意客户端调用任意模型**
  原生兼容 OpenAI Chat / Responses、Claude Messages、Gemini 三大协议，协议之间可双向转换：用 Claude Code 调 GPT、用 Codex 调 Claude、用 Gemini SDK 调 DeepSeek 都能直接跑通，工具调用、思考过程、联网搜索等能力在转换中尽量保持不丢失。

### 其他能力

- 接入 OpenAI、Claude、Gemini、Vertex、DeepSeek、通义千问、智谱、豆包、Ollama 等主流供应商
- 灵活定价：模型乘数 × 租户乘数 × 时段乘数，支持阶梯价、缓存价、按次 / 按秒计费
- 管理后台 + 租户控制台双独立用户体系，Request ID 贯穿全链路

> 在线演示地址：
> 
> 管理端：https://team-api.net/admin/, 用户名：admin，密码：team-api.net666
> 
> 用户端：https://team-api.net, 用户名：liu@163.com, 密码：Demo123456
> 
> 友好体验，请勿修改密码

---

## 项目截图

### 管理后台

<table>
  <tr>
    <td align="center"><strong>管理仪表盘</strong><br><img src="docs/screenshot/admin_dashboard.png" width="480"></td>
    <td align="center"><strong>用量统计</strong><br><img src="docs/screenshot/admin_usage_log.png" width="480"></td>
  </tr>
  <tr>
    <td align="center"><strong>请求日志</strong><br><img src="docs/screenshot/admin_request_log.png" width="480"></td>
    <td align="center"><strong>渠道监控</strong><br><img src="docs/screenshot/admin_channel_monitor.png" width="480"></td>
  </tr>
</table>

### 租户控制台

<table>
  <tr>
    <td align="center"><strong>租户仪表盘</strong><br><img src="docs/screenshot/tenant_dashboard.png" width="480"></td>
    <td align="center"><strong>团队详情</strong><br><img src="docs/screenshot/tenant_team_detail.png" width="480"></td>
  </tr>
  <tr>
    <td align="center"><strong>用量统计</strong><br><img src="docs/screenshot/tenant_usage_log.png" width="480"></td>
    <td align="center"><strong>组织设置</strong><br><img src="docs/screenshot/tenant_org_setting.png" width="480"></td>
  </tr>
  <tr>
    <td align="center"><strong>在线对话体验</strong><br><img src="docs/screenshot/tenant_playground_chat.png" width="480"></td>
    <td align="center"><strong>在线图像体验</strong><br><img src="docs/screenshot/tenant_playground_image.png" width="480"></td>
  </tr>
</table>

## 技术栈

| 层级 | 技术选型 |
|------|---------|
| 后端框架 | Go + [GoFrame v2](https://goframe.org/) |
| 数据库 | PostgreSQL 15 |
| 缓存 | Redis 7 + 内存缓存（双层） |
| 数据库迁移 | [Goose](https://github.com/pressly/goose) |
| 管理后台前端 | Vue 3 + Vite + [Arco Design Vue](https://arco.design/vue) + TailwindCSS |
| 租户控制台前端 | Vue 3 + Vite + [Naive UI](https://www.naiveui.com/) + TailwindCSS |
| 对象存储 | S3 / 阿里云 OSS / 腾讯云 COS |
| 前端包管理 | bun |

## 快速开始

### 环境要求

- Go 1.26+
- PostgreSQL 15+
- Redis 7+
- Node.js 18+ & bun（前端开发）
- [GoFrame CLI](https://goframe.org/pages/viewpage.action?pageId=1114260)（`gf` 命令）
- [Goose](https://github.com/pressly/goose)（数据库迁移）

### 1. 克隆仓库

```bash
git clone https://github.com/qianfree/team-api.git
cd team-api
```

### 2. 启动基础设施

使用 Docker Compose 启动 PostgreSQL 和 Redis：

```bash
docker compose -f manifest/docker/docker-compose.yaml up -d
```

### 3. 修改配置

复制并编辑配置文件：

```bash
cp manifest/config/config.yaml.example manifest/config/config.yaml
```

核心配置项：

```yaml
server:
  address: ":18888"

database:
  default:
    type: "pgsql"
    link: "pgsql:user:password@tcp(127.0.0.1:5432)/team-api?sslmode=disable"

redis:
  default:
    address: "127.0.0.1:6379"
    db: 0

jwt:
  secret: "your-secret-key-change-in-production"

crypto:
  encryptionKey: "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2"
```

### 4. 执行数据库迁移

```bash
make migrate-up
```

### 5. 启动后端服务

```bash
# 开发模式（热编译）
make run

# 或直接运行
gf run main.go
```

API 服务将在 `http://localhost:18888` 启动。

### 6. 启动前端（可选）

```bash
# 管理后台
cd web/admin
bun install
bun dev

# 租户控制台（另开终端）
cd web/tenant
bun install
bun dev
```


## API 接口

### AI 代理接口（OpenAI 兼容）

| 接口 | 说明 |
|------|------|
| `POST /v1/chat/completions` | 对话补全 |
| `POST /v1/embeddings` | 文本向量嵌入 |
| `POST /v1/images/generations` | 图像生成 |
| `POST /v1/audio/transcriptions` | 语音转文字 |
| `POST /v1/audio/translations` | 语音翻译 |
| `POST /v1/audio/speech` | 文字转语音 |
| `GET  /v1/models` | 获取可用模型列表 |
| `POST /v1/moderations` | 内容审核 |
| `POST /v1/rerank` | 重排序 |
| `WS   /v1/realtime` | 实时通信（WebSocket） |

**使用示例：**

```bash
curl http://localhost:18888/v1/chat/completions \
  -H "Authorization: Bearer your-api-key" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-4o",
    "messages": [{"role": "user", "content": "你好！"}]
  }'
```


## Docker 部署

### 快速部署（推荐）

只需两个文件，无需克隆整个仓库：

```bash
# 1. 创建部署目录
mkdir team-api && cd team-api

# 2. 下载 docker-compose.yaml 和示例配置
curl -O https://raw.githubusercontent.com/qianfree/team-api/main/manifest/docker/docker-compose.yaml
curl -O https://raw.githubusercontent.com/qianfree/team-api/main/manifest/docker/config.example.yaml

# 3. 编辑配置文件（修改数据库密码、Redis 密码、JWT 密钥、加密密钥等）
cp config.example.yaml config.yaml
vim config.yaml

# 4. 修改 docker-compose.yaml 中的密码（与 config.yaml 保持一致）
#    - POSTGRES_PASSWORD
#    - Redis --requirepass
vim docker-compose.yaml

# 5. 一键启动所有服务
docker compose up -d

# 6. 更新版本，建议只更新主程序，避免数据库版本更新后有新特性不兼容
docker compose pull app
docker compose up -d 
```

服务启动后访问 `http://localhost:18888`，首次部署会进入系统初始化向导（`/api/setup`）。

### 从源码构建

```bash
# 克隆仓库
git clone https://github.com/qianfree/team-api.git
cd team-api

# 构建并启动（多阶段构建：前端编译 → Go 编译 → 精简运行镜像）
docker compose --profile build up -d --build
```

也可以单独构建镜像推送到自己的 Registry：

```bash
# 构建镜像
docker build -t team-api:latest -f manifest/docker/Dockerfile .

# 指定版本号
docker build -t team-api:v1.0.0 --build-arg VERSION=v1.0.0 -f manifest/docker/Dockerfile .
```


### 配置说明

部署配置文件位于 `manifest/docker/`：

| 文件 | 用途 |
|------|------|
| `config.yaml` | 应用运行时配置（数据库连接、Redis、JWT 等） |
| `Dockerfile` | 多阶段构建（bun 前端 → Go 编译 → Alpine 运行） |
| `docker-compose.yaml` | 服务编排（PostgreSQL + Redis + App） |

### 审计日志独立数据库（可选）

大模型请求审计日志（`aud_request_logs`）体量大、写入频繁，可将其存到独立的 PostgreSQL 实例，与主业务库物理隔离，避免影响主库响应速度。其余审核表（操作日志、登录历史、敏感数据访问、内容过滤）数据量小，留在主库即可。

**1. 在独立库中建表：**

```bash
# 连接审计数据库执行建表脚本
psql -h host -p port -U user -d team-api-audit -f docs/audit-db-schema.sql
```

**2. 配置 `manifest/config/config.yaml`：**

取消 `database.audit` 分组的注释并填写连接信息：

```yaml
database:
  audit:
    type:     "pgsql"
    link:     "pgsql:user:password@tcp(127.0.0.1:5432)/team-api-audit?sslmode=disable"
    timezone: "Asia/Shanghai"
    maxIdle:  10
    maxOpen:  50
```

**3. 重启服务：**

```bash
make run
```

**工作原理：**

- 仅 `aud_request_logs`（大模型请求审计）走独立库，其余审计表仍在主库
- 配置了 `database.audit.link` 时，`aud_request_logs` 自动写入独立库；未配置时一切照常写入主库

## 开发指南

### 代码生成

GoFrame CLI 从定义文件自动生成样板代码：

```bash
# 从数据库表结构生成 DAO/DO/Entity
gf gen dao

# 从 Logic 层生成 Service 接口
gf gen service

# 从 API 定义生成 Controller
gf gen ctrl
```

**重要：** 新增 API 时必须按以下顺序执行：

1. 在 `api/` 中定义请求/响应结构体
2. 在 `internal/logic/` 中实现业务逻辑
3. 执行 `gf gen service`
4. 执行 `gf gen ctrl`

### Makefile 命令

```bash
make run             # 启动开发服务器（热编译）
make build           # 构建后端二进制（不含前端）
make build-web       # 仅构建前端资源
make build-all       # 前后端一体构建（前端嵌入二进制）
make tidy            # 整理 Go 模块依赖
make ctrl            # 从 API 定义生成 Controller
make dao             # 从数据库生成 DAO/DO/Entity
make service         # 从 Logic 层生成 Service 接口
make migrate-up      # 执行数据库迁移
make migrate-down    # 回滚上一次迁移
make migrate-status  # 查看迁移状态
```

## 主线路线图

1. 多语言（暂定简体中问和英文）
2. 运维监控，告警通知（渠道故障早知道，降低影响范围）
3. 开放平台（对接OA的能力，方便企业对接管理）

## 参与贡献

1. Fork 本仓库
2. 创建特性分支（`git checkout -b feature/amazing-feature`）
3. 提交更改（`git commit -m 'feat: 添加某功能'`）
4. 推送分支（`git push origin feature/amazing-feature`）
5. 发起 Pull Request

请遵循项目现有代码风格和 [Conventional Commits](https://www.conventionalcommits.org/zh-hans/) 提交规范。

项目当前由 qianfree 进行维护。未来如接受外部贡献，将在合并贡献前提供贡献者许可协议（CLA），以确保 AGPL 与商业授权的权利链清晰完整。

## 在线交流
欢迎加QQ群聊天吹水：1095286563

**提需求，反馈bug，摸鱼聊天都可以哦~**


## 许可证

Copyright (C) 2026 qianfree。 本项目社区版采用 [AGPL v3.0 或更高版本](LICENSE) 许可证。

### 核心要求

- **开源义务**：修改并分发本项目的代码，必须以相同协议开源
- **网络条款**：通过网络向用户提供基于本项目的服务（如 SaaS），也必须向用户开放修改后的源代码
- **自由使用**：个人学习、研究、内部使用、商业运营均可，前提是遵守上述开源义务

### 商业授权

如果你希望在不履行 AGPL 开源义务的情况下闭源使用本项目，需要单独获取商业授权，请联系：**406615373@qq.com**。
商业授权不转让本项目的著作权、专利权、商标权或其他知识产权，具体权利以双方签署的书面协议为准。


## 致谢

- [GoFrame](https://goframe.org/) — Go 应用开发框架
- [new-api](https://github.com/Calcium-Ion/new-api) — AI 网关参考实现
- [Naive UI](https://www.naiveui.com/) — Vue 3 组件库
