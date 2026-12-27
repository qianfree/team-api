# usage_detail 用量 JSON 改造开发计划

> 制定日期：2026-12-20（阶段 0/1 已于 2026-12-20 实施完成，见文末实施状态）
> 前置调研：《大模型Usage用量字段调研-2026年12月.md》（字段全集、口径关系、new-api 方言快照方案对照）
> 已确认技术路线：**三明治 JSON（normalized + snapshot + raw）+ 双轨演进（对账 → 结算切换）**

## 方案回顾

`bil_usage_logs` 新增 `usage_detail JSONB`，三层结构：

| 层 | 内容 | 消费方 |
|---|---|---|
| `normalized` | 归一后用量（现行 `common.Usage` 口径：含缓存总输入 + 5m/1h 双桶 + 模态 + tools + facts） | 现有计费引擎（不动）、查询展示 |
| `snapshot` | 上游原生方言快照（结构化）+ `semantic` / `source` / `estimated` 元字段 | 对账、审计、未来结算切换 |
| `raw` | 上游 usage JSON 原样（截断保护） | 兜底排障 |

双轨演进：**第一阶段快照只写不读（对账）；对账稳定一个计费周期后，第二阶段结算入口切到快照解码，归一层降级为展示形态**。计费 TTL 继续归一双桶，快照层保留 4 桶原值（cc/5m/1h/12h）。

## 阶段 0：存量缺口修复（P0 先行，与 JSON 落地正交）

| # | 任务 | 改动点 | 验收 |
|---|---|---|---|
| T0.1 | **Gemini toolUsePromptTokenCount 并入计费输入**（当前漏计费） | `relay/channel/gemini/response.go` `geminiUsageToCommon`：`PromptTokens = promptTokenCount + toolUsePromptTokenCount`（toolUse 是独立桶，不含 cached）；联动检查 `geminiToOpenAIResponse` 的 usage 换算 | 单测覆盖多轮 function calling 场景；计费回归用例 |
| T0.2 | **DeepSeek 缓存命中回填**（当前丢失） | `relaykit/dto` OpenAI `Usage` 加 `PromptCacheHitTokens`（json: `prompt_cache_hit_tokens`）解析；归一捕获处 `if CachedTokens == 0 && PromptCacheHitTokens > 0` 回填（参考 new-api canonical 行为） | deepseek 渠道实测 `cache_read_tokens` 非零 |
| T0.3 | Gemini `serviceTier` DTO 补充 + `cacheTokensDetails` / `toolUsePromptTokensDetails` 进归一 details | `relaykit/dto/gemini.go` + `geminiUsageToCommon` | DTO 单测 |
| T0.4 | Claude 新字段 DTO：`output_tokens_details.thinking_tokens`、`inference_geo`、`speed` | `relaykit/dto/claude.go` ClaudeUsage | DTO 单测 + 快照透传验证 |
| T0.5 | OpenAI `prompt_cache_options` 请求/回显 DTO（为 cache_mode 采集铺路） | `relaykit/dto/openai_responses.go` | DTO 单测 |

⚠️ T0.1 是计费口径变化（修正漏收，toolUse 按官方输入价计费），上线前与产品确认对存量租户的影响沟通口径。

## 阶段 1：三明治 JSON 落地

| # | 任务 | 改动点 | 说明 |
|---|---|---|---|
| T1.1 | 迁移 `000033_alter_bil_usage_logs_usage_detail.sql` | `migrations/`：`ADD COLUMN IF NOT EXISTS usage_detail JSONB` + COMMENT（goose up/down 幂等） | 不动现有标量列 |
| T1.2 | 方言快照结构 `DialectSnapshot` | `relay/common/usage.go`（或独立文件）：`{Semantic, Source, Estimated, OpenAIUsage?, ClaudeUsage?, GeminiUsageMetadata?}` 三选一指针 + 深拷贝方法；挂到 `common.Usage.Dialect`（`json:"-"`） | **侧车方案，不改 adaptor 函数签名**（`DoResponse` 返回值不变，快照随 Usage 携带） |
| T1.3 | 各 adaptor 填充快照 | `buildUsageFromClaude`（claude）、`handleChatNonStreamResponse`/`StreamHandler`/`responsesUsageToCommon`/realtime（openai 系）、`geminiUsageToCommon`（gemini）各自挂原生快照 | 快照 = 上游响应的原生 usage 结构深拷贝，**在归一发生前捕获** |
| T1.4 | 转换路径快照透传 | `relay/relaykit_bridge/response.go` / `stream.go`：**侧车跨桥原样携带，不重算**（借鉴 new-api `UsageFromOpenAI` 规则：已有快照无论方言直接过桥；仅无快照时按出站形态合成） | 多跳转换零损耗的关键 |
| T1.5 | `UsageRecord` + handler 填充 | `relay/common/provider.go` UsageRecord 加 `UsageDetail`；`relay_handler.go` 成功路径（~629）与失败路径（~1656）构建三层：normalized 从归一 Usage、snapshot 从侧车、raw 从上游响应体（截断如 8KB） | |
| T1.6 | 落库 | `internal/logic/relay/provider.go` `buildUsageLogDO` 序列化 JSONB（decimal→float64 注意 JSONB 陷阱，快照内金额字段 `.InexactFloat64()`） | 异步批量写入链路（UsageLogWriter）大小评估 |
| T1.7 | 详情 API 透出 | admin/tenant 用量日志详情接口返回 `usage_detail`（先整体返回，敏感字段裁剪后续按需） | 权限点配置 |
| T1.8 | 单测 | 三明治序列化黄金样例测试（三协议各一组真实 usage 报文 → 落库 JSON → 反序列化校验） | 覆盖率 ≥ 80% |

## 阶段 2：对账双轨（快照只写不读 → 读着对账）

| # | 任务 | 改动点 | 说明 |
|---|---|---|---|
| T2.1 | canonical 解码器（三套） | 新包 `internal/logic/billing/usageaudit`：从 `snapshot` 按方言解码出计费桶 `base / cacheRead / cc5m / cc1h` + 4 桶 TTL 明细（Claude：三项并列不扣减；OpenAI：input−cached−write；Gemini：prompt+toolUse−cached） | 口径规则来自调研报告第五节；与 `resolveTokenCounts` 独立实现，避免同源 bug |
| T2.2 | 对账 cron `usage_reconcile` | `internal/cmd/cmd.go:480` cron 注册点追加；nightly 扫前一天 `bil_usage_logs`（BRIN 索引按 created_at），快照重算费用 vs `actual_cost`/标量列，差异写应用日志 + Redis 计数（`usage:reconcile:diff:{date}`）+ 超阈值告警 | 第一版不建新表；差异明细查日志 |
| T2.3 | 差异分类 | 字段缺失类（快照有归一无）、口径类（解码规则差）、估算类（estimated=true 跳过） | 分通道统计 |
| T2.4 | 灰度 | 按渠道类型开关（sys_options `usage_reconcile_channels`），先 gemini/claude 后 openai | 分布式锁 key 唯一（参照现有 cron 约定） |

## 阶段 3：结算切换（条件触发：连续一个计费周期对账零口径类差异）

| # | 任务 | 改动点 | 说明 |
|---|---|---|---|
| T3.1 | 结算入口优先快照解码 | 结算调用点：`usage.Dialect != nil` 时经 canonical 解码取计费桶，归一层兜底（无快照的存量路径） | 回退开关 `sys_options billing_usage_source`（snapshot/normalized） |
| T3.2 | 快照 4 桶 TTL 保留 | canonical 解码输出 cc/5m/1h/12h 四桶原值进快照层（计费仍按归一双桶映射） | 对上游账单精确对齐 |
| T3.3 | 观察与收尾 | 切换后对账 job 保留 2 个周期；文档更新（调研文档追加实施状态章节） | |

## 风险与对策

| 风险 | 对策 |
|---|---|
| `bil_usage_logs` 是最大写入表，JSONB 增大单行 | raw 层 8KB 截断；快照只存原生 usage 不存响应体；压测写入吞吐（wrk 脚本已有） |
| 流式多帧快照被中间帧覆盖 | 侧车只在最终 usage 上挂（流式以终帧为准），中间帧不带 |
| 转换路径快照丢失（bridge 忘记透传） | T1.4 集中在 bridge 两处收口；单测覆盖 openai↔claude↔gemini 六方向 |
| JSONB decimal 序列化陷阱 | 遵循 AGENTS.md：decimal 进 JSONB 前 `.InexactFloat64()`；黄金样例测试卡死此规则 |
| T0.1 计费口径变化引发租户账单波动 | 上线前产品确认；灰度先开非生产渠道验证 |
| 对账 job 扫描压力 | 按天分区 + BRIN 已有；夜间低峰 cron；单批限量 |

## 验收标准（对齐 AGENTS.md Definition of Done）

每任务交付满足：单测覆盖 ≥ 80%（计费/口径逻辑必须有）、goose 迁移可重复执行、错误码与中文提示完整、日志含 request_id、新增端点配置权限点、核心模块 Code Review 后合入、OpenAPI 文档同步（T1.7）。

## 排期建议

| 阶段 | 工作量 | 备注 |
|---|---|---|
| 阶段 0 | 1–2 天 | 独立可先行合入，不依赖 JSON |
| 阶段 1 | 3–5 天 | 主体改造 |
| 阶段 2 | 2–3 天 | 对账双轨 |
| 观察期 | 1 个计费周期 | 对账零差异是阶段 3 的准入条件 |
| 阶段 3 | 1–2 天 | 条件触发 |

## 任务依赖关系

```
T0.1 ──┐
T0.2 ──┼── 可独立先行合入
T0.3-5 ┘
T1.1 → T1.2 → T1.3 → T1.4 → T1.5 → T1.6 → T1.7 → T1.8
                                   ↓
                          T2.1 → T2.2 → T2.3 → T2.4
                                           ↓ (观察期零差异)
                                    T3.1 → T3.2 → T3.3
```

---

## 实施状态（2026-12-20）

### 阶段 0：存量缺口修复 ✅ 已完成

| 任务 | 落点 | 状态 |
|---|---|---|
| T0.1 Gemini toolUse 并入计费 | `geminiUsageToCommon`（+toolUse）、`geminiToOpenAIResponse`、`gemini/claude_bridge.go` `claudeInputTokens`、relayconvert `geminiBillingUsage`、`gemini_to_openai_response/stream`、`gemini_to_claude_response`——计费归一/两向出站视图三处口径全部对齐，单测 `TestGeminiUsageToCommon_ToolUsePromptBilled` | ✅ |
| T0.2 DeepSeek 缓存回填 | `dto.UsageWithDetails.PromptCacheHitTokens` + `common.ApplyPromptCacheHitFallback`（官方字段优先不覆盖），接入 openai 非流式 + 两处流式 | ✅ |
| T0.3 Gemini serviceTier | `GeminiUsageMetadata.ServiceTier`（第 11 个官方字段） | ✅ |
| T0.4 Claude 新字段 | `ClaudeUsage.OutputTokensDetails.ThinkingTokens` / `InferenceGeo` / `Speed`（快照层保留） | ✅ |
| T0.5 OpenAI prompt_cache_options | `dto.PromptCacheOptions`（请求 + 响应回显） | ✅ |

### 阶段 1：三明治 JSON 落地 ✅ 已完成

| 任务 | 落点 | 状态 |
|---|---|---|
| T1.1 迁移 | `000033_alter_bil_usage_logs_usage_detail.sql`（已 goose up，gen dao 完成） | ✅ |
| T1.2 侧车结构 | `relay/common/usage_dialect.go`：`DialectSnapshot`（Semantic/Source/Estimated + 三方言指针 + Raw）+ 深拷贝 Clone + 便捷构造器；挂在 `common.Usage.Dialect`（`json:"-"`，不改 adaptor 签名） | ✅ |
| T1.3 adaptor 填充 | claude（`buildUsageFromClaude` 全路径含中断）、openai chat 非流式（含 raw）/流式 ×2、responses（`responsesUsageToSnapshot` 对位）、realtime（累计值标 Estimated）、gemini（全路径）、**openai→claude 非流式（持有原始 body，挂真原生快照）** | ✅ |
| T1.4 bridge 透传 | 流式：终帧 dto usage 留存 → 转换结束后合成 openai 方言快照（Source=上游格式）；非流式：`UsageFromConvertedChatResponse` 加 source 参数（ollama 传入） | ✅ |
| T1.5 填充三层 | `UsageRecord.UsageDetail` + `common.BuildUsageDetailDoc`；成功路径 / 失败含 token 路径（流中断，快照=终帧原生值）/ realtime 路径 | ✅ |
| T1.6 落库 | `buildUsageLogDO` → `jsonNullIfEmpty(marshalUsageDetail(...))`，raw 层不 sanitize（防破坏 JSON 转义） | ✅ |
| T1.7 API 透出 | 管理端 `AdminUsageLogItem.UsageDetail`（全量三明治）；**租户端仅透 normalized 层**（`ParseUsageDetailNormalized`，snapshot/raw 与 billing_snapshot 同原则禁下发） | ✅ |
| T1.8 测试 | `usage_dialect_test.go`（Clone 隔离/raw 截断/HasTokens/三方言组装/nil 场景/回填）+ gemini toolUse 单测；主仓 + relaykit 全量测试通过 | ✅ |

### 阶段 2：对账双轨 ✅ 已完成（2026-12-20）

| 任务 | 落点 | 状态 |
|---|---|---|
| T2.1 canonical 解码器 | `internal/logic/billing/usageaudit/canonical.go`：三方言独立解码（anthropic 三项并列不扣减 / openai 子集扣减 + TTL 归一 + DeepSeek 回填 + base 钳 0 / gemini toolUse 并入 + thoughts 输出桶），**与 resolveTokenCounts 独立实现** | ✅ |
| T2.2+T2.3 对账逻辑 | `reconcile.go`：扫前一天 success 且带 usage_detail 的记录（500 行/批按 id 翻页），快照解码桶 vs 标量列推算桶，差异分 7 类（snapshot_missing / estimated_skip / **cache_read_missing / cache_write_missing**（重点抓的丢失类）/ input_mismatch / output_mismatch / base_mismatch），Redis 计数 `usage:reconcile:{date}:*`（7 天过期）+ 差异样本日志 Warning | ✅ |
| T2.4 灰度 | cron `usage_reconcile`（05:40，注册于 `cmd.go registerCronJobs`）；设置注册表新增 `usage_reconcile_enabled`（默认 false）+ `usage_reconcile_channel_types`（渠道类型过滤，空 = 全部） | ✅ |
| 测试 | `usageaudit_test.go`：三方言口径、TTL 归一、DeepSeek 回填、钳 0、差异分类 7 场景 | ✅ |

对账启用路径：管理后台「数据治理」分类打开「启用用量快照对账」→（可选）填渠道类型限定 → 次日 05:40 首跑，结果看应用日志 `usage_reconcile:` 前缀与 Redis 计数。

### 已知边界（后续增强）

- **任务链路**（`task/async_polling.go`）的用量无 `common.Usage` 对象（HostUsage/Facts 通道），快照暂不覆盖——任务用量对账走 billing_snapshot.per_second，双轨对账第一版范围=同步对话链路
- **bridge 流式快照为转换产物形态**（OpenAI 口径，Source 标上游格式）：relayconvert 转换器内部消费了上游原生报文，跨转换器的侧车透传需在 relaykit dto 加挂点，留给阶段 3 前按需实施（原生直通路径不受影响）
- 实施中修复了一个 Edit 意外引入的回归：`dto.UsageWithDetails.CompletionTokenDetails` 的 json tag 曾被误改为单数 `completion_token_details`（官方为复数），已恢复并被现有单测守住
