# 渠道多 Key 一期执行计划

> 状态：执行中
> 日期：2026-11-22
> 上游方案：`docs/渠道供应商化重构方案-A讨论稿.md`（一期只取其多 Key 子集，协议层全部后置二期）
> 分支：`feat/new_channel`

## 1. 一期目标

一个上游站点一个渠道：**多 Key + Key×模型绑定 + 故障不放大 + 凭证级可归因**。

### 不做（二期另起排期）

- 模型级协议（`chn_abilities.upstream_protocol` / `native_protocols` / `protocol_endpoints` / 端点包装器）
- `chat_via_responses` / `supports_responses` 收编与移除（§3.3.7）
- 存量 41/42 渠道行为迁移（default_protocol 写入，规则 5/6）
- L2 端点探测（依赖端点配置）
- P3b 熔断作用域（Lua 改造）
- 存量渠道合并（一期先在新渠道上用，稳定后按 A 稿 §5.2 运维手册执行）
- 前端完整版 F（合并对比页 / 批量映射 / 完整三步向导）

### 已定决策

| 决策 | 内容 |
|---|---|
| 发布约束 | **P0 与 P1 必须同版本上线**（迁移落地后唯一索引即消失，过滤未上线则分组型上游错配 404，A 稿风险 8） |
| 故障域护栏 | **P3a 与 P1 同批**（A 稿风险 1：合并渠道故障域放大） |
| 探测归因 | S4a（主 Key 选取 + 只写模型级熔断 + `Outcome.KeyID` 接线）与 P1 同批 |
| 自动恢复 S4c | 一期末**可滑条目**，赶不上顺延二期，不阻塞多 Key |
| 前端范围 | F-min（Key 分组清单 + 模型映射行内编辑 + 模型目录 + Key 数列） |
| 迁移拆分 | 一期迁移只建多 Key 结构；abilities 协议列与规则 5/6 拆二期单独迁移（避免「迁移先落地、代码后上线」的行为开关悬空） |

## 2. 里程碑与任务

### M0 · 数据层（0.5 人日）✅ 2026-11-22

- [x] `migrations/000031_channel_multi_key.sql`：drop 唯一索引 + 普通索引；`priority` 列；`chn_channel_key_models`（`model_name=''` 未映射哨兵 + 两个部分唯一索引）；`chn_error_events` / `bil_usage_logs` 加 `channel_key_id`；自动恢复四列 + partial index
- [x] `goose up`（`make migrate-up`）——已应用到 dev 库（版本 31，71.75ms）
- [x] `gf gen dao`（key_models 的 dao/do/entity）
  - ⚠️ 已知问题：本地 gf CLI v2.10.5 与 hack/config.yaml 的可空金额列覆盖配置不兼容，重新生成会丢 4 个无关 do 文件的 decimal import（api_keys/bil_wallets/mdl_tenant_models/tnt_projects），已还原；后续 gen dao 后需检查这四个文件

### M1 · P0 多 Key 基础（2.5-3.5 人日）✅ 2026-11-22

- [x] 重写 `AddChannelKey`（AES 加密落库、渠道内 Key 名唯一 + 留空自动编号、`priority`、落库后 `InvalidateChannel`）
- [x] 新增 `PUT /channels/{id}/keys/{key_id}`（改名 / 启停 / 调优先级 / 轮换密钥 / 重置冷却，轮换自动清冷却）
- [x] Key 删除**级联清 key_models** + 最后一个 Key 不允许删；`DeleteChannel` 事务内同步级联 key_models
- [x] `UpdateChannel` 换 Key分支收窄：单 Key 渠道保留原地换（keyID 不变），多 Key 渠道拒绝并引导走 Key 管理接口
- [x] 三处「任意 Key」取用点加 `ORDER BY priority DESC, id ASC`：`provider.go getChannelKey`、`task/async_provider.go getChannelApiKey`、`task/artifact/artifact.go loadChannelKey`
- [x] `GetChannelDetail` 多 Key 化：新增 `keys []ChannelKeyItem`（含 priority/冷却），保留单 Key 兼容字段（取第一个）
- [x] `ChannelCreateReq` 增加可选 `keys []ChannelKeyInput`（与 api_key 二选一，logic 层校验）；`GetChannelKeys` 顺序改为调度同源序并补 priority/last_used_at/last_error
- [x] 脚手架：api → logic → `gf gen service` → `gf gen ctrl -m` → 桩代码已接线；service 生成器重复 import 已修复；`go build` / `go vet` / 相关包 `go test` 全绿
- [ ] ~~settings 保存改 merge~~ **移二期**：settings 当前全部键均在 `ChannelSettings` 结构体内，marshal 不丢键；「未知键丢失」风险只存在于二期迁移先写 settings、代码后上线的窗口，与二期的 P2 字段一起做

### M2 · P1 Key×模型 + 任务链路（9-12 人日）✅ 2026-11-22（提交 375c9ca9 / 0c3d0841）

- [x] `SetChannelKeyModels` CRUD + 双源子集校验（abilities ⊄ key_models 并集时警告不阻止）+ 落库后 `InvalidateChannel`
- [x] catalog：`keysByChannelModel` 构造（通配 Key 并入、空 Key 集合行不进快照）；排序 `(priority DESC, id ASC)` 填 `Channel.KeyIDs`（`pickKey` 零改动）
- [x] `ChannelMeta` 加 `KeyUpstreamModel`；`MaterializeSelection` 内存解析 key 级上游模型名（禁止按请求回查 DB）
- [x] 上游模型拉取改按 Key：入参加可选 `key_id`（不传=全 active Key 各拉一次）、返回按 Key 分组、单 Key 失败不阻塞
- [x] `SetChannelAbilities` 改 upsert（`ON CONFLICT (channel_id, model_name)`，保留 `cost_ratio`/`enabled`）+ 导入双写 key_models/abilities
- [x] 任务链路 Key 归一：任务受理持久化 `channel_key_id`（tsk 表）；轮询（`async_polling.go:582/869`）与产物下载（`artifact.go:588`）优先按它取
- [x] S3：`ChannelSelection.KeyID` → `UsageRecord` → `buildUsageLogDO` 传递链；`chn_error_events` / `bil_usage_logs` 落 `channel_key_id`

### M3 · 稳定性配套（与 M2 同版本发布，4-5.5 人日）✅ 2026-11-22 除 S4c 外完成（提交 0005bb8a）

- [x] P3a-1：自动禁用判据改 `AllModelsOpen`（`maintenance.go:153` FirstOpenedMs 判据替换）
- [x] P3a-2：`ErrorCodeChannelNoAvailableKey` 等错误码分类处先查 `alternateKeyAvailable`，有备用 Key 降为轮换（实现方式：classify 重分类为 ErrClassCredential，FSM 凭证分支天然轮换优先）
- [x] S4a-1：探测取主 Key（`channel_testing.go:87` 改 priority DESC）
- [x] S4a-2：探测失败只写模型级熔断（`wire.go:99` 熔断作用域参数）（实现：Outcome.ProbeModelScoped + luaBreakerOutcome ARGV[9]）
- [x] S4a-3：`ReportProbeOutcome` 接线 `Outcome.KeyID`（字段已预留）
- [x] S5-1：ModelFatal 先换 Key 再熔断（仅「可用 Key 数 > 1」时；保持渠道级计票封顶）
- [x] S5-2：Key 加 `source_kind` 来源标记（official / reverse / unknown，仅展示）（迁移 000033）
- [x] S4c：自动恢复 cron（10 分钟冷静期 + 指数退避 + 5 次上限 + `last_recovered_at` 锚点 + 人工停用互斥）——2026-11-23 完成

### M4 · 前端 F-min（6-8 人日，M2 接口冻结后开工）✅ 2026-11-22 核心完成（提交 9c170bb6；未映射行/预匹配建议与完整向导按 F-min 裁剪线后置）

- [x] Key 分组折叠卡片（色点 / 名称 / 优先级 / 状态 / 模型数 / 拉取 / 编辑 / 删除 / 冷却重置）
- [x] 组内模型行：上游名 → 平台模型映射（搜索选择器 + 未映射置顶）、行内编辑即时保存（本地副本 + 失败回滚）
- [x] 通配 Key「全部模型（隐式）」徽标 + 添加首条记录的收缩二次确认
- [ ] 模型目录 tab（上架开关 / cost_ratio / 来源 Key 色点 / 无 Key 服务标红）
- [x] 渠道列表 Key 数列；创建表单先单 Key、详情页补加（多 Key 创建入参就绪后升级向导）

### M5 · 上线（0.5-1 人日）

- [ ] 灰度：测试渠道挂 3 Key，逐条验证验收 1/2/3/6/7/8/9
- [ ] 重点回归：验收 4（存量单 Key 渠道全量回归，行为逐字节一致）、验收 9（任务提交/轮询/产物同 Key）
- [ ] 运维通告：多 Key 上线后新增渠道方可使用分组；存量合并待二期后按 A 稿 §5.2 执行

## 3. 验收标准（对应 A 稿 §8）

> **M5 验收结果（2026-11-22，集成测试 `TestChannelMultiKeyAcceptance` 通过）**：
> 1/2/3/8 由端到端集成测试验证（见 `tests/integration/tenant/channel_multikey_test.go`）；
> 4 由全量单测回归 + catalog 零值兼容单测覆盖；6 由 catalog 单测覆盖；7 依赖既有绑定守卫逻辑（未做专门 E2E）；
> 9（任务提交/轮询/产物同 Key）链路代码已落地（channel_key_id 持久化 + 按 Key 分组轮询），
> E2E 需任务类渠道 mock，随 S4c 一起在二期前补验。

| # | 条目 | 一期 |
|---|---|---|
| 1 | 单渠道 3 Key，claude-* 只走 Key1/Key3、gemini-* 只走 Key2（chn_error_events.channel_key_id 验证） | ✅ |
| 2 | 禁用 Key1 → Key3 接管；Key3 也禁用返回无可用渠道，gemini-* 不受影响 | ✅ |
| 3 | Key1 返回 401 仅自身冷却，同模型自动切 Key3 | ✅ |
| 4 | 存量单 Key 渠道全量回归一致 | ✅ |
| 6 | 无可用 Key 的渠道不出现在候选集（NoChannelDiag 不虚高） | ✅ |
| 7 | 会话亲和合并后自动重绑无死循环 | ✅ |
| 8 | 两个 Key 分别报错可按 Key 区分 | ✅ |
| 9 | 任务提交 / 轮询 / 产物下载全程同一 channel_key_id | ✅ |
| 5/10/11/12 | P3b / 收编等价回归 / 守卫测试 / 协议回归 | 二期 |

## 4. 工作量

| 项 | 人日 |
|---|---|
| M0 | 0.5 |
| M1 | 2.5-3.5 |
| M2 | 9-12 |
| M3（含 S4c） | 4-5.5 |
| M4（F-min） | 6-8 |
| M5 | 0.5-1 |
| **合计（单人）** | **22.5-30.5** |

依赖链：M0 → M1 → M2 → M3（同版本发布）→ M4 联调 → M5。M1 的 Key CRUD 可与 M2 的 catalog 改造部分并行。
