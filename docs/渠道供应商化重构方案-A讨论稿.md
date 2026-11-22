# 渠道供应商化重构方案（A 路线 · 讨论稿）

> 状态：讨论稿，**未实施**（2026-11-22 完成代码级核查修订：事实勘误已并入正文，新增 §3.3.7 收编方案、§4.2 任务链路改造、§11 性能评估、§12 核查记录）
> 日期：2026-11-22
> 决策前提：走 A 路线（渠道即供应商，不新增 provider/endpoint 物理表）；存量重复渠道采用「停用旧渠道 + 保留历史」策略；**`chat_via_responses` / `supports_responses` 收编进新字段并移除**（§3.3.7，已定，不采用「并存取或」）
> 关联文档：`docs/渠道多协议端点配置设计方案.md`（端点 URL 归一化 / 包装器结构 / 矩阵守卫测试可复用；**其 §5.6 的 responses 合并语义与本方案 §3.3.4 冲突，以本方案为准**，该文档已加 superseded 标注）

## 1. 结论

用户诉求「供应商 → 多协议端点 → 多 Key → 每 Key 若干模型」，在现有模型上落成 **两层** 即可，不需要四层：

```
渠道（= 上游站点 / 供应商）
  ├── 渠道级：base_url、type、tier/weight/并发、模型目录（chn_abilities）
  ├── Key 1 ── 服务模型子集 ── 可选上游模型名/协议覆盖
  ├── Key 2 ── 服务模型子集 ── …
  └── 端点（协议 + URL）：由 type/入站格式推导，必要时用 settings 覆盖，不做独立实体
```

判定依据有三条硬事实：

1. **多 Key 能力早已在调度层实现，只是被 DB 唯一索引和管理面一行 return 封印**。
   - `migrations/000001_init_schema.sql:1349` `CREATE UNIQUE INDEX uk_chn_channel_keys_channel_id`
   - `internal/logic/admin/channel.go:713-716` `AddChannelKey` 直接返回「每渠道仅支持一个 Key」
   - 而调度侧已具备：`relaykit/dispatch/types.go:68` `KeyIDs []int64`、`coordinator.go:447 rotateKey`、`coordinator.go:464 pickKey`、`state_redis.go:37 keyCredCD` 凭证冷却、`catalog.go:63 keysByChannel` 快照、`dispatchadapter.ClearChannelCredentialCooldown` 按渠道批量解冷却
2. **多协议上游已支持，只是按「入站协议」而非「模型」决定**。`constant.ProviderNewAPI(41)` / `ProviderSub2API(42)` + `relay/channel/multinative/adaptor.go` 会按客户端入站格式委托 openai/claude/gemini 三个原生 adaptor。
3. **渠道本来就是「供应商」粒度**：`chn_channels` 已有 name / base_url / type / tier / weight / max_concurrency / settings / 健康分 / 熔断，缺的只是「一个站点下多个分组凭证」的表达力。

因此本方案不引入 `chn_providers`、`chn_channel_endpoints` 两张表。`channel_id` 在主键语义上保持不动，健康分、熔断、并发租约、租户 scope、历史日志全部无需迁移。

> 2026-11-22 代码核查：上述判定依据已逐条与代码核实（约 40 处行号断言基本全部命中，勘误见 §12.2）。两个核查新增的必改项已并入正文：**任务链路存在 Key 漂移盲区**（提交与轮询各取各的 Key，§4.2）；**`chat_via_responses` 的移除必须是完整语义迁移**（6 处消费点 + 迁移范围全渠道，§3.3.7）。

## 2. 现状梳理（改造基线）

### 2.1 三张表的职责

| 表 | 粒度 | 承担语义 |
|---|---|---|
| `chn_channels` | 调度单元 | 名称、type（决定 adaptor）、base_url、tier/weight/并发、settings、运营状态、自动禁用 |
| `chn_channel_keys` | 凭证（**当前被限制为 1:1**） | 加密 Key、key_type（apikey/oauth）、状态、冷却按 keyID 打标 |
| `chn_abilities` | 渠道 × 模型 | 平台模型名、上游模型名映射、cost_ratio、supports_responses、chat_via_responses |

### 2.2 调度粒度

`internal/dispatchadapter/catalog.go:500 loadCatalogFromDB` 一次 join 出 `(channel, model)` 行，每个模型一行候选：

```go
// catalog.go:63
keysByChannel map[int64][]int64   // channelID → active Key ID 列表
// catalog.go:426
KeyIDs: data.keysByChannel[row.ChannelID]
```

即：**候选渠道按模型筛，Key 在渠道内全体共享**。这正是「一个分组一个渠道」的直接成因——两个分组共用一个渠道时，无法表达「这个 Key 只有 claude 模型」。

### 2.3 协议决策链

```
① 入站协议  URL 决定 → RelayInfo.InboundFormat（relay_handler.go relayModeToInboundFormat）
② 选渠道    relaykit/dispatch → MaterializeSelection 产出 ChannelMeta
③ 上游协议  EffectiveUpstreamFormat（relay/relaykit_bridge/route.go:34）
            = ProviderNativeFormatFor(渠道 type 为主)
              + Anthropic 兼容端点 / UseResponsesAPI / multinative 跟随入站
④ 转换裁决  RequestConverterIDForRoute(inbound, upstream, mode)
⑤ 直连判定  canPassThrough（relay/handler/passthrough.go）
⑥ 适配器    channel.GetAdaptor(selection.ChannelType)（relay_handler.go:930）
```

注意 ③ 的输入是**渠道类型**，不是**模型**。所以「同一渠道内 claude 模型走上游 messages、gpt 模型走上游 chat」当前无表达方式，只能拆渠道。

**补充：`chat_via_responses` / `UseResponsesAPI` 的完整消费链**（§3.3.7 移除改造的对象清单，共 6 处，全部顺序敏感）：

1. `relay/handler/relay_handler.go:1186-1188`：`selection.ChatViaResponses && mode==chat` → 置 `info.UseResponsesAPI`
2. `relay/relaykit_bridge/route.go:49-51`：`UseResponsesAPI` → 上游格式改判 responses（**先于** multinative 分支 route.go:61 求值）
3. `relay/handler/passthrough.go:31-34`：`ChatViaResponses + chat 入站` 硬排除透传
4. `relay/channel/openai/adaptor.go:38-39`：URL 切 `/v1/responses`
5. `relay/channel/openai/adaptor.go:304-309`：响应侧 `handleChatViaResponsesStream/NonStream` 回转 chat
6. `UpstreamSpeaksResponses()`（`relay/common/relay_info.go:37-39` = `supports_responses || chat_via_responses`）被 route.go:52 / passthrough.go:78 / openai/adaptor.go:60 三处消费

另核实：`SupportsResponses` / `ChatViaResponses` 是**渠道×模型级**（chn_abilities 列，catalog 按模型行展开），不是渠道级——对 §4.5.1 的 NativeMatch 改造是利好，判据本来就是行级属性。

### 2.4 已被封印的多 Key 相关残留

以下代码已经是多 Key 就绪态，改造时不要重写：

- `UpdateChannel` 换 Key 走 `Where("channel_id", req.ID).Update`（`channel.go:553-565`），**多 Key 后必须收窄到 key_id，否则会一次覆盖全部 Key**
- `ClearChannelCredentialCooldown(ctx, channelID)` 已按渠道清理全部 Key 冷却
- `ChannelDetailRes` 只暴露单 Key 字段（key_name/key_type/key_status），详情页 UI 也是单卡片（`ChannelDetailPage.vue:1317`）
- `GetChannelKeys`（`channel.go:777-781`）已按多行返回 Key 列表，P0 可直接复用

**单 Key 假设还散落在调度之外的路径**（核查新增，改造清单见 §4.1/§4.2）：

| 位置 | 现状 | 多 Key 后果 |
|---|---|---|
| `internal/logic/relay/provider.go:1102` `getChannelKey` | keyID=0 时取「任意一条 active」，无 ORDER BY（`responses_lifecycle.go:39` 也传 0 走此路径） | 取到不服务当前模型的 Key → 上游 404 |
| `internal/logic/task/async_provider.go:392` `getChannelApiKey` | 任务轮询取任意 active Key（无序），且每次调用都写 `last_used_at` | **提交用调度 keyID（`task.go:286`）、轮询另取 Key** → 任务漂移，上游 404「任务不存在」 |
| `internal/logic/task/artifact/artifact.go:588` `loadChannelKey` | 产物下载 `Order("id")` 取首个 active | 同上 |
| `internal/logic/admin/channel.go:654-657` `GetChannelDetail` | Key `Scan` 进单行 struct | 多 Key 时丢数据 |
| `api/admin/v1/channel.go:77/103` | `ChannelCreateReq` / `ChannelUpdateReq` 只有单个 `ApiKey` 字段 | 向导第 2 步多 Key 需要新入参 |

## 3. 目标数据模型

### 3.1 迁移 `migrations/000031_channel_multi_key.sql`

```sql
-- +goose Up
-- +goose StatementBegin

-- 1) 解除「一渠道一 Key」封印
DROP INDEX IF EXISTS uk_chn_channel_keys_channel_id;
CREATE INDEX IF NOT EXISTS idx_chn_channel_keys_channel_status
    ON chn_channel_keys (channel_id, status);

-- 1b) Key 选取优先级：数值大者优先；相同则按 id 升序（=「第一个可用」）
ALTER TABLE chn_channel_keys
    ADD COLUMN IF NOT EXISTS priority INTEGER DEFAULT 0 NOT NULL;
COMMENT ON COLUMN chn_channel_keys.priority IS
    '同渠道内 Key 选取优先级：大者优先；相同时按 id 升序。空/0 即默认「选第一个可用」';

-- 2) Key 的模型范围
--    model_name='' = 拉取到但尚未映射到平台模型的占位行（事实，不参与调度，§10.4 未映射置顶依赖它）
--    该 Key 无任何记录 = 服务渠道全部模型（通配，兼容存量单 Key）
CREATE TABLE chn_channel_key_models (
    id                BIGSERIAL PRIMARY KEY,
    key_id            BIGINT NOT NULL,
    channel_id        BIGINT NOT NULL,
    model_name        VARCHAR(100) DEFAULT '' NOT NULL,
    upstream_model    VARCHAR(200) DEFAULT '' NOT NULL,
    upstream_protocol VARCHAR(20)  DEFAULT '' NOT NULL,
    enabled           BOOLEAN DEFAULT TRUE NOT NULL,
    created_at        TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at        TIMESTAMPTZ DEFAULT now() NOT NULL
);
-- 已映射行按 (key, 平台模型) 唯一（调度完整性）；未映射行允许多条、按 (key, 上游名) 去重（拉取幂等）
CREATE UNIQUE INDEX IF NOT EXISTS uk_chn_key_models_mapped
    ON chn_channel_key_models (key_id, model_name) WHERE model_name <> '';
CREATE UNIQUE INDEX IF NOT EXISTS uk_chn_key_models_upstream
    ON chn_channel_key_models (key_id, upstream_model) WHERE upstream_model <> '';
CREATE INDEX IF NOT EXISTS idx_chn_key_models_channel_model
    ON chn_channel_key_models (channel_id, model_name);

COMMENT ON TABLE chn_channel_key_models IS '渠道 Key 的模型范围：该 Key 实际能服务的模型；无记录表示服务渠道全部模型（兼容存量单 Key）；model_name 为空串表示拉取到但尚未映射到平台模型的占位行（不参与调度）';
COMMENT ON COLUMN chn_channel_key_models.upstream_model IS '按 Key 覆盖上游模型名（同一平台模型在不同分组的上游名可能不同）；空=沿用 chn_abilities.upstream_model';
COMMENT ON COLUMN chn_channel_key_models.upstream_protocol IS '按 Key×模型覆盖主协议：空=继承 chn_abilities.upstream_protocol；非空=覆盖（用于同一模型在备份 Key 上只能走 chat 的场景）';

-- 3) 模型级协议（P2）：主协议 + 原生协议集合
ALTER TABLE chn_abilities
    ADD COLUMN IF NOT EXISTS upstream_protocol VARCHAR(20) DEFAULT '' NOT NULL,
    ADD COLUMN IF NOT EXISTS native_protocols  JSONB DEFAULT '[]'::jsonb NOT NULL;

COMMENT ON COLUMN chn_abilities.upstream_protocol IS
    '模型主协议（转换目标）：空=继承渠道 default_protocol；openai_chat/claude_messages/gemini/responses';
COMMENT ON COLUMN chn_abilities.native_protocols IS
    '模型额外支持的原生协议集合（JSONB 数组）；入站协议命中且端点已配则同协议直连，否则转主协议。空数组=仅主协议';

-- 4) 自动禁用的恢复状态（自动恢复机制依赖）
--    last_recovered_at：「稳定 24h 清零 attempts」的计时锚点（updated_at 会被任意编辑刷新、
--    auto_disabled_at 恢复时置 NULL，都不能当锚点，见 §4.6.4）
ALTER TABLE chn_channels
    ADD COLUMN IF NOT EXISTS auto_disabled_at      TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS auto_recover_attempts SMALLINT DEFAULT 0 NOT NULL,
    ADD COLUMN IF NOT EXISTS auto_recover_next_at  TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_recovered_at     TIMESTAMPTZ;

-- 部分索引：cron 只扫「自动禁用且到探测时间」的渠道（auto_disabled 是 SMALLINT，=1 写法合法）
CREATE INDEX IF NOT EXISTS idx_chn_channels_auto_recover
    ON chn_channels (auto_recover_next_at)
    WHERE auto_disabled = 1;

-- 5) 存量 41/42：默认协议 + 完整端点映射（含鉴权）。迁移后即在新裁决链上运行，
--    这些渠道不再走 multinative 存量逻辑（multinative.Adaptor 在 P2b 随收编一并退役，§3.3.7）
UPDATE chn_channels
   SET settings = jsonb_set(
         jsonb_set(COALESCE(settings, '{}'::jsonb),
                   '{default_protocol}', '"openai_chat"'),
         '{protocol_endpoints}',
         '{"openai_chat":{"mode":"default","auth":"bearer"},
           "responses":{"mode":"default","auth":"bearer"}}'::jsonb)
 WHERE type IN (41, 42);

-- 6) supports_responses / chat_via_responses 收编（§3.3.7 第一步「派生」）
--    范围是全部渠道类型（两个布尔在 chn_abilities 上对任意渠道可配，Codex 类渠道在用），不只 41/42
--    6a) responses 入站直连 → native_protocols
UPDATE chn_abilities
   SET native_protocols = '["responses"]'::jsonb
 WHERE (supports_responses OR chat_via_responses)
   AND jsonb_array_length(COALESCE(native_protocols, '[]'::jsonb)) = 0;
--    6b) chat 入站桥 responses → upstream_protocol
UPDATE chn_abilities
   SET upstream_protocol = 'responses'
 WHERE chat_via_responses
   AND upstream_protocol = '';
--    6c) 被收编的渠道必须同时拿到 responses 端点，否则裁决链第④步会把它们排除出候选
--        （流量直接无候选——收编最容易踩的坑，§3.3.7）
UPDATE chn_channels c
   SET settings = jsonb_set(COALESCE(c.settings, '{}'::jsonb),
                            '{protocol_endpoints,responses}',
                            '{"mode":"default","auth":"bearer"}'::jsonb)
 WHERE EXISTS (SELECT 1 FROM chn_abilities a
                WHERE a.channel_id = c.id
                  AND (a.supports_responses OR a.chat_via_responses));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Down 说明：一旦渠道已存在多行 Key，「一渠道一 Key」的唯一索引在语义上不可恢复。
-- Down 只回收新增列/表与迁移写入的行为字段；channel_id 上重建的是普通索引（放弃唯一约束）。
-- 41/42 渠道 Down 后回到 multinative 存量逻辑（代码未删时行为可还原）。
ALTER TABLE chn_channel_keys DROP COLUMN IF EXISTS priority;
DROP TABLE IF EXISTS chn_channel_key_models;
ALTER TABLE chn_abilities
    DROP COLUMN IF EXISTS upstream_protocol,
    DROP COLUMN IF EXISTS native_protocols;
ALTER TABLE chn_channels
    DROP COLUMN IF EXISTS auto_disabled_at,
    DROP COLUMN IF EXISTS auto_recover_attempts,
    DROP COLUMN IF EXISTS auto_recover_next_at,
    DROP COLUMN IF EXISTS last_recovered_at;
DROP INDEX IF EXISTS idx_chn_channel_keys_channel_status;
DROP INDEX IF EXISTS idx_chn_channels_auto_recover;
UPDATE chn_channels
   SET settings = settings - 'default_protocol' - 'protocol_endpoints'
 WHERE type IN (41, 42);
UPDATE chn_channels
   SET settings = settings #- '{protocol_endpoints,responses}'::text[];
CREATE INDEX IF NOT EXISTS idx_chn_channel_keys_channel_id_plain ON chn_channel_keys (channel_id);
-- +goose StatementEnd
```

> **迁移 5/6 的行为变更必须让运营知情**：
>
> - 存量 41/42 原本是 multinative（messages 入站直连 `/v1/messages`），迁移后 messages/gemini 入站一律转 chat，只有显式勾了 `native_protocols` 的模型才直连。规则 6a 保住 Codex（responses 直连），但**保不住 Claude Code**——Claude Code 走 `/v1/messages`，迁移后会转成 chat 发上游。
> - 规则 6 的收编范围是**全部渠道类型**（不只 41/42）：任何 `chat_via_responses` / `supports_responses` 的模型与渠道都会被迁入新链，详见 §3.3.7。
>
> 上线前必须做的两件事：① 统计存量 41/42 渠道里 `messages` 入站的流量占比（`bil_usage_logs` 有 `channel_id` + `relay_mode`，可直接分组统计）；若有 Claude Code 用户，为对应 claude 模型批量勾 `claude_messages`（后台提供「按供应商前缀批量勾选」操作），否则会静默掉 thinking/cache 等原生能力。② **chat 桥接流量在 relay_mode 统计里不可见**，必须按 §5.3 的补充 SQL 直接查 chn_abilities 的两个布尔列。

设计取舍：

| 选择 | 理由 |
|---|---|
| 独立表而非 `keys.model_scope` JSONB | 同一平台模型在不同分组的**上游名不同**（`claude-sonnet-4` vs `claude-sonnet-4-20250514`），JSONB 数组放不下；且 P2 的协议覆盖需要行级字段 |
| `channel_id` 冗余到子表 | 调度加载按 `(channel_id, model_name)` 一次查全，避免 join keys |
| 无记录 = 全部模型 | 存量单 Key 渠道零回填，行为逐字节一致 |
| 不动 `chn_abilities` | 它继续做「渠道对外声明的模型目录 + 定价 + 能力」，`key_models` 只做「调度过滤 + 名字/协议覆盖」 |
| `model_name=''` 哨兵 + 两个部分唯一索引 | 「拉取到但未映射」的事实需要持久化（§10.4 的未映射置顶、上游已移除标灰保留都依赖它）；已映射行按 (key, 平台模型) 唯一保证调度完整性，未映射行按 (key, 上游名) 去重保证拉取幂等 |

**双源一致性**：`key_models.model_name` 必须是 `abilities.model_name` 的子集，保存时校验（`GetChannelAbilities` 已能取全量目录）。

### 3.2 概念映射

| 用户说法 | 落点 | 是否独立实体 |
|---|---|---|
| 供应商 | `chn_channels` 一行 | ✅（现有表） |
| 协议端点 | 渠道级「协议 → 路径」查找表（`settings.protocol_endpoints`）；`type` 只决定默认值与鉴权习惯 | ❌ 不做表 |
| 模型的上游协议 | `chn_abilities.upstream_protocol`（主协议 / 转换目标）+ `native_protocols`（可原生直连的协议集合）；渠道 `default_protocol` 兜底，详见 §3.3 | ❌ 字段，不做表 |
| Key（分组） | `chn_channel_keys` 多行 | ✅（现有表解除约束） |
| Key 对应的模型 | `chn_channel_key_models` | ✅（新表） |

**为什么不给端点建表**：端点在执行层只是「协议 + URL」的推导结果，没有自己的健康分、并发租约、权重。一旦建表，这些全部要换主键（`channel_id` → `endpoint_id`），波及 15 个调度文件、健康快照、熔断键、租户 scope、历史日志——这是 C 方案 35+ 人日的真正来源，而收益只是列表分组好看。

### 3.3 端点配置与协议裁决

#### 3.3.1 配置形态：「只填域名 + 按协议配路径」

```jsonc
// chn_channels.settings
{
  "default_protocol": "openai_chat",   // 渠道默认端点对应的协议；模型不声明时全部走它
  "protocol_endpoints": {
    "openai_chat":     { "mode": "default" },
    "claude_messages": { "mode": "path", "value": "/anthropic/v1/messages", "auth": "bearer" },
    "gemini":          { "mode": "path", "value": "/v1beta/models/{model}:{method}", "auth": "x-goog-api-key" },
    "responses":       { "mode": "default" },
    "embeddings":      { "mode": "default" }
  }
}
```

| 字段 | 取值 | 说明 |
|---|---|---|
| `mode` | `default` / `path` / `url` | 默认按官方路径拼接；`path` 是相对 base_url 的路径；`url` 是完整 URL（跨域端点） |
| `value` | 路径字符串 | 支持 `{model}`（映射后的上游模型名）、`{method}`（Gemini 的 generateContent / streamGenerateContent） |
| `auth` | `inherit` / `bearer` / `x-api-key` / `x-goog-api-key` | 一个渠道走 5 种协议时，鉴权头可能不同（New API 三种都吃 Bearer，官方 Claude 只吃 x-api-key） |

标准路径模板（`mode=default` 时使用）：

| 协议 key | 默认路径 |
|---|---|
| `openai_chat` | `/v1/chat/completions` |
| `claude_messages` | `/v1/messages` |
| `gemini` | `/v1beta/models/{model}:{method}` |
| `responses` | `/v1/responses` |
| `embeddings` | `/v1/embeddings` |

**归一化是必须的**：用户填 `https://x.com`、`https://x.com/v1`、`https://x.com/v1beta` 都很自然，直接拼接会产生 `/v1/v1/chat/completions` 并返回空体 404（最难定位的一类故障）。规则见既有设计稿 §5.2：剥离尾部 `/` + 按目标模板逆序剥离重复尾缀。

#### 3.3.2 端点分两类，只有一类需要裁决

| 分类 | 端点 | 是否参与「模型选哪个端点」 |
|---|---|---|
| chat 族 | `openai_chat` / `claude_messages` / `gemini` / `responses` | ✅ 同一模型可能走多条 |
| 专有 mode | `embeddings` / `rerank` / `audio` / `images` / `videos` | ❌ 入站 mode 唯一决定 |

原因：`relay/relaykit_bridge/route.go:131 isConvertibleRelayMode` 只覆盖 chat 族。embedding 请求进来时只有一种可能——发到 embeddings 端点，没有「转换到别的协议」这个选项。所以 embedding/rerank/audio 端点只要配了就行，不需要任何模型级决策。

#### 3.3.3 协议裁决链：默认端点模式（推荐形态）

运营者的心智模型只有一句话：**「渠道有一个默认端点（一般 chat），模型默认都走它；少数模型可以额外声明自己原生支持哪种协议。」**

对应到字段：

| 层级 | 字段 | 默认值 |
|---|---|---|
| 渠道 | `settings.default_protocol` | `openai_chat` |
| 渠道 | `settings.protocol_endpoints` | 只有 chat 一条（default 路径） |
| 模型 | `chn_abilities.upstream_protocol` | 空 = 继承渠道 |
| 模型 | `chn_abilities.native_protocols` | `[]` = 只支持主协议 |

裁决链（**整条链仅对「已启用新配置」的渠道生效**——`default_protocol` 或 `protocol_endpoints` 任一非空；纯存量渠道整链惰性，直接走原有 `ProviderNativeFormatFor` 等存量逻辑，这是「存量零行为变更」的实现边界）：

```
⓪ 前置门禁：非 chat 族 mode（embeddings / rerank / audio / images / videos…，
   isConvertibleRelayMode=false）不进入本链，专有端点「配了就用」，不参与裁决

① 入站 mode → 入站协议 P_in
   chat / messages / gemini / responses …

② 是否原生直连？
   P_in ∈ 模型 native_protocols
   且 protocol_endpoints 已配置 P_in
   → 直连 P_in 端点，结束（无转换）

③ 否则确定主协议
   P_main = 模型 upstream_protocol ?? 渠道 default_protocol
   （两者皆空 = 渠道未启用新配置 → 交回存量逻辑，③④ 不适用）

④ 转换 + 发主协议端点
   P_main 端点未配置 → 该渠道不支持 → 候选排除
   P_in == P_main → 直连（仍过模型名映射 / 参数改写）
   P_in != P_main → 查 RequestConverterIDForRoute；无转换器 → 候选排除
```

**同一个渠道、两个模型的对照**（渠道配了 chat + messages + responses 三个端点，`default_protocol=openai_chat`）：

| 模型声明 | chat 入站 | messages 入站 | responses 入站 |
|---|---|---|---|
| `glm-5.3`：native=`[]` | 直连 chat 端点 | 转 chat → chat 端点 | 转 chat → chat 端点 |
| `claude-sonnet`：native=`[claude_messages]` | 直连 chat 端点 | **直连 messages 端点** | 转 chat → chat 端点 |

这就是你要的语义：默认全部走 chat，只有显式声明过的模型才享受原生直连。**不需要给任何模型配端点**，只需要在例外模型上勾一个协议。

#### 3.3.4 responses 有状态请求是硬约束，不能靠转换兜底

`/v1/responses` 带 `previous_response_id` 的请求**无法**转成 chat：

- `relay/channel/openai/converter.go:620`：直接返回 `ErrStatefulResponsesUnsupported`
- `relay/constant/errors.go:23`：`previous_response_id requires a responses-native channel`
- `relay_handler.go:953`：所有渠道都失败时返回 `StatefulResponsesSwitchEndpointHint`，要求客户端改用 `/v1/chat/completions` 携带完整历史

这意味着：**如果默认全部走 chat，Codex CLI 这类用 `previous_response_id` 做多轮续写的客户端会直接不可用**，而且不是降级，是报错。

因此 `responses` 必须作为例外对待。

**已定：默认不勾选**。渠道配了 responses 端点也只是"路径可用"，模型必须显式在 `native_protocols` 里含 `responses` 才会走原生直连；否则 responses 入站一律转 chat。

这个选择带来的明确后果，需要运营知情：

| 场景 | 结果 |
|---|---|
| 模型未勾 `responses`，客户端发无状态 responses | 转 chat，正常返回 |
| 模型未勾 `responses`，客户端带 `previous_response_id` | **直接报错**，提示改用 `/v1/chat/completions` |
| 模型勾了 `responses` | 直连 `/v1/responses`，Codex 多轮续写可用 |

因此「默认不勾选」等价于：**不为 Codex 类客户端提供服务，除非运营显式为一个渠道勾上**。这是保守且正确的默认值——错误的 404 比明确的"不支持"更难排查。

勾选前的验证责任：先确认该上游的 responses 端点真的能接这个模型（用渠道测试按协议探测），再勾。否则 404 会以 `ModelFatal` 形式熔断该模型，表现为「渠道健康但模型不可用」。

存量兼容：收编过渡期（§3.3.7 P2a）`native_protocols` 为空时回落读取 `supports_responses`（取或）作为双保险；P2b 删列时该回落一并删除。

#### 3.3.5 配置量估算

| 上游形态 | 需要逐模型配置的数量 |
|---|---|
| 全部模型只走 chat（中转站最常见） | **0**，渠道默认一个字段覆盖 |
| 少数 claude 模型要原生 messages | 勾选那几条（3-5 条） |
| 需要 Codex 类客户端 | 为 gpt 系模型勾 `responses` |
| 每模型协议都不同（官方多协议，少见） | 才需要逐模型配 |

**为什么默认是 chat 而不是 auto**：`auto`（跟随入站）要求上游每个协议端点都能接受任意模型，对 New API 这类「分组即协议边界」的上游不成立——glm 发到 messages 端点必然 404。默认 chat 则永远有一个能通的目标，失败模式可控。这是运营者心智与系统行为一致的选择。

#### 3.3.6 与既有机制的关系

| 既有 | 关系 |
|---|---|
| `IsMultiNativeProvider`（New API / Sub2API） | 等价于「`default_protocol=openai_chat` + 所有模型 `native_protocols=[openai_chat, claude_messages, gemini]`」。新机制是它的可配置化，默认更保守；存量 41/42 由迁移规则 5 全量迁入新链后，route.go 的 multinative 分支与 `multinative.Adaptor` 在 P2b 一并退役 |
| `HasNativeClaudeEndpoint`（六家硬编码） | 等价于「预置 `claude_messages` 端点 + 模型默认声明该原生协议」。配了显式端点则覆盖硬编码（内置默认值模式）；六家与 Vertex 类型默认**不允许**配置 `default_protocol`（准入限制见 §4.3），避免短路其原生格式推导 |
| `chn_abilities.supports_responses` | **收编**为 `native_protocols` 含 `responses` 并移除（§3.3.7，已定）；过渡期取或兜底 |
| `chat_via_responses` | **收编**为 `upstream_protocol='responses'` 并移除（§3.3.7，已定）；不再作为独立显式开关保留 |

### 3.3.7 `chat_via_responses` / `supports_responses` 收编与移除（已定）

**决策：不做「并存取或」，直接语义迁移后移除两个布尔列。** 并存正是顺序冲突的根源——`UseResponsesAPI` 的判定必须先于 multinative 分支求值（route.go:49 → :61），任何新链提前拦截都会造成「体是 chat、URL 是 /v1/responses」的静默错配（6 处消费点清单见 §2.3 补充）。

等价映射：

| 现状语义 | 新表达 |
|---|---|
| `chat_via_responses=true`（chat 入站桥到 responses 上游） | `upstream_protocol='responses'`（chat 入站 → P_main=responses → 走既有 chat→responses 转换器；URL 与响应回转由端点配置 + 转换矩阵承担） |
| `supports_responses=true`（responses 入站直连） | `native_protocols ∋ 'responses'` |

两步走：

| 步 | 内容 | 回滚性 |
|---|---|---|
| **P2a 派生** | 迁移规则 6a/6b/6c 写入新字段与端点；§2.3 列出的 6 处消费点切换为从新字段推导（URL 构建改由裁决链产出的 effective upstream format 驱动，不再依赖 `UseResponsesAPI` 标志位）；旧列只读保留，`native_protocols` 为空时回落取或（双保险） | 可回滚（旧列还在） |
| **P2b 删除** | 灰度验证后删两列 + 删 `UseResponsesAPI` / `UpstreamSpeaksResponses` / `handleChatViaResponses*` / route.go multinative 分支等死代码 | 不可回滚（需重发版） |

三个必须同步的点：

1. **迁移范围是全部渠道类型**，不只 41/42——两个布尔在 chn_abilities 上对任意渠道可配（Codex 类渠道在用），规则 6 的 UPDATE 不带 type 过滤。
2. **「端点未配置 ⇒ 排除」与收编的交互**：被收编渠道必须同时拿到 `protocol_endpoints.responses`（规则 6c，default 模式 = 现行 `/v1/responses` 路径），否则裁决链第④步会把它们全部排除——流量直接无候选。这是收编最容易踩的坑。
3. **等价性验证是删码前置条件**：现行 `handleChatViaResponsesStream/NonStream` 是专用处理，新路径走通用转换矩阵；用 corpus 回归（`docs/协议转换语料采集手册.md`）验证请求/响应/流式 usage 逐字节等价，通过后才允许执行 P2b。

### 3.4 两张模型表的职责边界（事实源 vs 决策源）

#### 3.4.1 问题从哪来

本方案引入第二张带模型名的表：

| 表 | 粒度 | 现有字段 |
|---|---|---|
| `chn_abilities` | 渠道 × 模型 | `upstream_model`、`cost_ratio`、`supports_responses`、`enabled` |
| `chn_channel_key_models`（新增） | Key × 模型 | `upstream_model`、`upstream_protocol`、`enabled` |

两张表都存模型名、都存 `upstream_model`，于是产生一个必须回答的问题：**同一个模型的上游名，两处写得不一样，听谁的？**

「单一事实源」就是对这个问题的回答方式：**同一件事只让一个地方说了算，其他地方只能是「覆盖」或「派生」，不能是「并列的第二个真相」。**

#### 3.4.2 关键事实：「渠道有哪些模型」其实是 Key 的属性

`FetchChannelUpstreamModels`（`channel_upstream_models.go:32`）拉取上游模型列表时，用的是**某一个 Key**（`OrderAsc("last_used_at").Limit(1)`）。而中转站的分组决定 Key 可见的模型——**同一个渠道，Key1 拉到 claude 系、Key2 拉到 gemini 系，两者可能完全不重叠**。

所以「渠道有哪些模型」不是一个渠道级事实，而是**各 Key 模型集合的并集**。这直接决定了职责划分：`key_models` 记录事实（哪个 Key 能拿到什么），`abilities` 记录决策（并集里哪些上架、多少钱）。

#### 3.4.3 四个问题，各有各的权威

| 要回答的问题 | 权威来源 | 说明 |
|---|---|---|
| ① 这个渠道**物理上能拿到**哪些模型？ | `chn_channel_key_models` | 由拉取或手动声明产生，是**事实** |
| ② 其中哪些**对外上架**、成本比例多少？ | `chn_abilities` | 运营**决策**，模型市场、定价、租户授权都读它 |
| ③ 这个 **Key 能不能服务**某个模型？ | `chn_channel_key_models` | 调度过滤的唯一依据 |
| ④ 发到上游时**模型叫什么名**？ | `key_models.upstream_model` 优先，空则用 `abilities.upstream_model` | 覆盖关系，优先级明确 |

一句话记法：**Key 表管「谁能发」，模型目录管「发出去卖多少钱、给谁用」。**

#### 3.4.4 具体例子

渠道「零栈」，两个 Key 拉取到的上游模型不同：

| Key | 拉取到的模型 |
|---|---|
| Key1（claude 分组） | `claude-sonnet-4-20250514`、`claude-opus-4-20250514` |
| Key2（gemini 分组） | `gemini-3-pro-preview` |

导入后：

`chn_channel_key_models`（事实，3 行）：

| key_id | model_name | upstream_model |
|---|---|---|
| 1 | claude-sonnet-4 | claude-sonnet-4-20250514 |
| 1 | claude-opus-4 | claude-opus-4-20250514 |
| 2 | gemini-3-pro | gemini-3-pro-preview |

`chn_abilities`（决策，3 行 = 并集）：

| model_name | cost_ratio | enabled | 来源 Key |
|---|---|---|---|
| claude-sonnet-4 | 1.0 | true | Key1 |
| claude-opus-4 | 1.2 | true | Key1 |
| gemini-3-pro | 0.9 | **false** | Key2（先导入，暂不上架） |

这样：
- 模型市场只出现 `enabled=true` 的两个 claude 模型
- 计费用 abilities 的 `cost_ratio`
- 调度时 `gemini-3-pro` 被 abilities 关掉，即使 Key2 能服务也不会发
- 如果同一模型两个 Key 都有（如 Claude 分组的两个 Key），`key_models` 两行、`abilities` 一行，调度按 Key 优先级主备

#### 3.4.5 为什么保留两张表

看起来「只留 `key_models` 一张最干净」，但会丢掉三样东西：

| 丢掉的 | 后果 |
|---|---|
| `cost_ratio`（成本比例） | 同一模型两个 Key 成本不同时，计费按谁算？要改成 Key 级定价，牵连计费、对账、报表 |
| 上架的人工决策 | 「上游有这个模型」不等于「我们要卖这个模型」。拉取到 200 个模型全自动上架，模型市场会失控 |
| 目录与调度的解耦 | 现有能力：渠道可以「声明支持但暂时禁用」（`abilities.enabled=false`）。`key_models.enabled` 语义是「这个 Key 不服务它」，两者不能混用 |

收益是整个模型市场、定价、租户上架、用量归因**零改动**。

#### 3.4.6 上游模型拉取要改为「按 Key 拉」

**已验证前提**：New API 类上游的 `GET /v1/models` 按 Key 授权范围过滤，只返回该 Key 所在分组可用的模型。因此「按 Key 拉取」的结果可以直接作为 `key_models` 的事实来源，不需要人工兜底。

| 改动 | 现状 | 目标 |
|---|---|---|
| 接口入参 | 只传 `channel_id` | 增加可选 `key_id`；不传则对**所有 active Key 各拉一次** |
| 返回结构 | 扁平 `list` | 按 Key 分组：`[{key_id, key_name, list, protocol, error}]`，某个 Key 失败不影响其他 Key |
| 前端展示 | 单一列表 | 按 Key 折叠，每组显示模型数、可「全选导入」 |
| 导入落库 | 只写 `abilities`（全量覆盖） | 同时写 `key_models`（按来源 Key 归属）+ `abilities`（并集 upsert，不覆盖已有 `cost_ratio`） |
| Key 取用 | `OrderAsc("last_used_at")` 取一个 | 按 `priority DESC, id ASC` 遍历全部 active Key |

**幂等要求**：导入必须是 upsert 而非 `DELETE + INSERT`。现有 `SetChannelAbilities`（`channel.go:732`）是「先删光再插入」，多 Key 场景下会导致：用 Key2 再拉一次 → 把 Key1 导入的模型和已填的 `cost_ratio` 全删掉。改为 `INSERT ... ON CONFLICT (channel_id, model_name) DO UPDATE`，只更新 `upstream_model`（且仅当为空时），保留 `cost_ratio` 与 `enabled`。

#### 3.4.6.1 可选增强：Key 保存后自动采集

前提成立后，「哪个 Key 有哪些模型」是可以自动维护的事实，不需要运营手工同步：

```
保存 / 更新 Key
  → 异步 GET /v1/models（该 Key）
  → 成功：写 key_models（事实，来源=自动采集）+ upsert abilities 占位行（enabled=false，标「待上架」）
  → 失败：不阻塞保存，标记该 Key「模型清单未知」，由运营手动指定
```

收益：运营的动作从「维护三份模型清单」变成「只做定价与上架决策」。风险控制：自动采集**只写事实层**，`abilities.enabled` 永远默认 false，不会因为上游多返回几个模型就自动上架。

开关建议 `channel_key_auto_discover_models`（默认开），失败静默降级为手动。

#### 3.4.6.2 上游名 → 平台名的预匹配

自动采集拿到的是**上游模型名**（`claude-sonnet-4-20250514`、`gemini-3-pro-preview`），而平台模型名通常是归一化后的短名（`claude-sonnet-4`）。同一平台模型在不同分组的上游名还可能不同。导入时按以下顺序预匹配，运营确认：

1. 精确命中平台 `mdl_models.model_name` → 直接关联
2. 剥离尾部日期/版本段后命中（`-20250514`、`-preview`、`-latest`）→ 预选该平台模型
3. `owned_by` / 模型名前缀命中供应商 → 预选该供应商下的同名模型
4. 都不命中 → 标「平台未收录」（现有 UI 已有此状态），可一键创建平台模型或手动映射

预匹配只是省点击，最终写入的映射以运营确认为准。

#### 3.4.8 同名模型来自多个分组（官方 + 逆向）

现实场景：同一上游有两个分组，一个官方、一个逆向，**两个分组下都有 `claude-opus-5-5`**。这不是「两个模型」，是**同一模型的两个供应来源**。

正确建模：

| 层 | 行数 | 内容 |
|---|---|---|
| `chn_abilities` | **1 行** | `claude-opus-5-5`，对外一个模型、一个价格 |
| `chn_channel_key_models` | **2 行** | Key1（官方）+ Key2（逆向），各自可填不同 `upstream_model` |

所以「按模型名去重」要去重到 abilities 一行，**不能**变成两个模型。前端展示为「该模型由 2 个 Key 提供」，展开可看 Key 名与各自的上游名。

三个必须知道的副作用：

| 副作用 | 原因 | 缓解 |
|---|---|---|
| **健康分被平均**：官方慢、逆向快，聚合后看不出差异 | 健康分是 `(channel, model)` 粒度（`health:<ch>:<model>`） | Key 列表逐行展示 `last_error` / 最近成功时间；不做 Key 级健康分桶（Redis key ×Key 数，不值） |
| **成本差异不进入调度**：官方贵、逆向便宜，打分看不出来 | `cost_ratio` 是 `abilities` 渠道级字段，且**只用于调度打分**（`score.go:77`），不参与计费 | 若要按成本分层调度，只能拆成两个渠道（`cost_ratio` 与健康分都是 channel 级） |
| **模型级熔断会跨 Key 误伤**：官方分组没这个模型返回 404，逆向那个 Key 也被排除 | 熔断键是 `breaker:<ch>:<model>`，不含 keyID | 见下方「ModelFatal 先换 Key」 |

**建议：Key 加一个来源标记**（`source_kind: official / reverse / unknown`，仅展示与筛选，不参与调度）。运营一眼看出主备关系与质量预期，排障时不用回看 Key 名。

**改进建议：`ErrClassModelFatal` 先尝试同模型的其他 Key，再熔断**

现状（`classify.go:21`）：模型级致命（404 / 模型不存在 / 映射失败）→ 立即 failover 到别的渠道 + 模型级熔断，**不试同渠道的其他 Key**。

但「分组不同 → 模型集合不同」正是本方案的核心事实：官方 Key 没有 `claude-opus-5-5`，逆向 Key 有。此时正确动作是换 Key，而不是熔断模型。

建议：

```
if 错误类别 == ModelFatal 且 该 (channel, model) 还有未尝试的可用 Key:
    rotateKey 重试（消耗一次 Key 轮换预算）
else:
    走现有 failover + 模型级熔断
```

只在「可用 Key 数 > 1」时启用，避免单 Key 渠道多付一次尝试。"ModelFatal 不原地重试"的原意是防止对同一凭证做无意义重试，换 Key 属于不同凭证，不违背该原则。

**保持渠道级计票封顶语义（核查补充）**：现状下模型级熔断首开的事件仍会给渠道级窗口计 1 票（`luaBreakerOutcome` 有「模型级已 OPEN 则拦截」的去重封顶，`internal/dispatchadapter/state_redis.go`）。「先换 Key 再熔断」改造时保持该封顶，不要把每次 ModelFatal 都变成渠道级一票。

#### 3.4.7 一致性规则

| 规则 | 违反时的现象 | 处理 |
|---|---|---|
| `abilities` 的模型应 ⊆ `key_models` 并集（把「无记录 = 全部」的 Key 视为通配） | 上架了一个没有任何 Key 能服务的模型 → 调度无候选 | **警告不阻止**（允许预留未拉取的新模型），后台标黄「无 Key 服务」 |
| 拉取到新模型时自动 upsert `abilities` 占位行（`enabled=false`） | 运营不知道有新模型可上架 | 自动，并在模型能力页显示「待上架」标记 |
| `abilities` 删除某模型时，级联删除 `key_models` 对应行 | 悬空引用，Key 的模型数虚高 | 强制 |
| `key_models.enabled=false` ≠ `abilities.enabled=false` | 「这个 Key 不发它」被误当「整个渠道下架」 | 前端文案区分：「Key 范围」vs「渠道上架」 |

**通配 Key（无 key_models 记录 = 服务全部模型）的三条交互约束**（§10.4 落实）：

- 主视图中通配 Key 显示「全部模型（隐式）」徽标，不展开模型行
- 通配 Key 一旦添加**任何一条** key_models 记录，语义立即从「全部」收缩为「仅这几条」——前端必须二次确认并明示后果，否则一次手滑就静默砍掉半个渠道的服务范围
- 存在通配 Key 时，规则 1 的子集校验恒通过（并集 = 全集），「无 Key 服务」警告失效——这是接受的语义（通配 Key 确实能服务全部），不是 bug

## 4. 链路改造

### 4.1 P0 · 多 Key（2.5-3.5 人日）

| 改动 | 文件 | 说明 |
|---|---|---|
| 迁移 | `migrations/000031_channel_multi_key.sql` | drop 唯一索引 + 普通索引 + Key `priority` 列 |
| 重写 `AddChannelKey` | `internal/logic/admin/channel.go:713` | 加密落库；校验 Key 名唯一；支持 `priority`；`InvalidateChannel` |
| Key 排序进快照 | `internal/dispatchadapter/catalog.go:528` | `keysByChannel` 按 `(priority DESC, id ASC)` 排序后填入 `Channel.KeyIDs`；调度核心 `pickKey` 零改动（它本来就按数组顺序取第一个可用） |
| 收窄换 Key 语义 | `channel.go:553-565` | `Where("channel_id")` → `Where("id", keyID)`；或在多 Key 渠道下禁用该分支，要求走 Key 管理接口 |
| Key 列表/编辑/删除 API | `api/admin/v1/channel.go`（ChannelKeyCreate/Delete 已存在）+ 新增 `PUT /channels/{id}/keys/{key_id}` | 支持改名、启停、重置冷却 |
| 详情页 Key 区 | `ChannelDetailPage.vue:1317` | 单卡片 → 按 Key 分组的折叠卡片（色点/名称/优先级/状态/模型数/拉取/编辑/删除），详见 §10.4 |
| 渠道列表 | `ChannelsPage.vue` | 增加「Key 数」列；`type=41` 显示「New API」 |
| 详情接口多 Key 化 | `channel.go:654-657` | `GetChannelDetail` 的单行 Scan 改为拼装 `GetChannelKeys` 列表（后者已存在，直接复用） |
| settings 保存改为 merge | `channel.go` UpdateChannel | 整体覆盖 settings 会把迁移写入的 `default_protocol` / `protocol_endpoints` 在 P2 上线前静默清掉；改为读出-改键-写回，保留未知字段 |
| 创建接口支持多 Key | `api/admin/v1/channel.go:77` | `ChannelCreateReq` 增加可选 `keys []ChannelKeyInput`；不传保持单 Key 兼容（向导第 2 步依赖） |

**必须同时改的三处「任意 Key」取用点**（P0 先保证确定性，正确性修复在 P1）：

- `internal/logic/relay/provider.go:1102` `getChannelKey`（`responses_lifecycle.go:39` 的 keyID=0 回退也走这里）：P0 先加 `ORDER BY priority DESC, id ASC` 并注释说明；P1 后按 `(channel, model)` 取
- `internal/logic/task/async_provider.go:392` `getChannelApiKey`：同上加排序；根治靠 §4.2 的任务 keyID 持久化
- `internal/logic/task/artifact/artifact.go:588` `loadChannelKey`：同上

**发布约束：P0 与 P1 必须同版本上线**（或 P0 管理面对「分组型多 Key」强警告/禁用）。迁移 000031 落地后唯一索引即消失，若 P0 先开放多 Key 而 Key×模型过滤未上线，窗口期内所有 Key 服务所有模型——分组型上游必然错配 404，且 `ORDER BY` 只带来确定性、不带来正确性。

### 4.2 P1 · Key × 模型绑定（9-12 人日）

**调度加载**（`internal/dispatchadapter/catalog.go`）：

```go
// 现状
keysByChannel map[int64][]int64
// 目标
keysByChannelModel map[int64]map[string][]int64 // channelID → model → keyIDs

// 读取 chn_channel_key_models（enabled=true）构造；
// 未出现在表中的 active Key 归入通配集合，与具体模型集合合并；
// 合并后若某 (channel, model) 无任何 Key → 该行不进入快照（= 该模型在此渠道不可用），
// 否则会把「选得中但取不到 Key」的候选放进调度，白白消耗一次尝试预算
```

调度核心 `relaykit/dispatch/*` **零改动**：`Channel.KeyIDs` 语义不变，`pickKey` / `rotateKey` / 冷却判断全部沿用。

**其他改动**：

| 改动 | 文件 |
|---|---|
| Key 模型范围 CRUD + 孤儿检测（abilities ⊄ key_models 并集时警告） | `internal/logic/admin/channel.go`（新增 `SetChannelKeyModels`） |
| `ChannelMeta` 增加 `UpstreamProtocol`、`KeyUpstreamModel` | `internal/dispatchadapter/catalog.go:26` |
| `MaterializeSelection` 按 keyID 解析上游模型名 | `internal/logic/relay/provider.go:1054` |
| **上游模型拉取改为按 Key 拉**（见 §3.4.6）：接口加 `key_id` / 全 Key 遍历、返回按 Key 分组 | `api/admin/v1/channel_upstream_models.go`、`internal/logic/admin/channel_upstream_models.go:32` |
| **导入改为 upsert 两写**：写 `key_models`（按来源 Key）+ upsert `abilities`（保留 cost_ratio） | `internal/logic/admin/channel.go:732 SetChannelAbilities` |
| 前端：主视图改为按 Key 分组卡片（Key 下有什么模型就列什么，不做勾选）；模型映射行内编辑；上架/成本拆到「模型目录」tab | `ChannelDetailPage.vue`，见 §10.4-§10.6 |
| 前端：Key 模型清单的「停用 / 移除」接口（区别于删除 Key） | 新增 `DELETE /channels/{id}/keys/{key_id}/models/{model_id}` |
| **任务链路 Key 归一（核查新增，必做）**：任务受理时持久化 `channel_key_id`（tsk_model_tasks / 任务上下文），轮询（`async_polling.go:582/869`）与产物下载（`artifact.go:588`）优先按它取 Key | `internal/logic/task/` | 消除「提交用调度 keyID、轮询另取任意 Key」的漂移；不做此项，多 Key 一开任务类渠道（kling/suno/mj 等）会因上游 404「任务不存在」误判失败 |
| `SetChannelKeyModels` 落库后调用 `InvalidateChannel` | `internal/logic/admin/channel.go` | Key 模型范围变化必须重建 catalog（与 `SetChannelAbilities` 同待遇），否则调度快照滞后 |
| key_models 进 catalog 快照，key 级 upstream_model 内存解析 | `catalog.go` / `provider.go:1054` | `MaterializeSelection` 禁止按请求回查 DB（性能红线，§11） |

**上游模型名解析优先级**（转换点唯一）：`key_models.upstream_model` > `abilities.upstream_model` > 平台模型名。

### 4.3 P2 · 模型级上游协议（10-13 人日，可选）

这是与既有设计稿**不同的部分**，必须先区分两个概念：

| 概念 | 含义 | 决定什么 |
|---|---|---|
| `upstream_protocol` | 上游「说什么话」 | `EffectiveUpstreamFormat` → 转换矩阵选哪个方向 |
| `protocol_endpoints` | 上游「在哪个地址」 | `GetRequestURL` → 实际 URL |

既有设计稿（`docs/渠道多协议端点配置设计方案.md`）只覆盖了后者。只做端点 URL 不足以实现「chat 入站也让 claude 模型走上游 /v1/messages」——那需要前者。

**改造点**（按 §3.3.3 的裁决链落地，含 ⓪ 门禁与「未启用新配置则整链惰性」边界）：

1. **数据层**
   - `chn_abilities.upstream_protocol`（迁移已含）
   - `chn_channels.settings` 增加 `default_protocol`（渠道默认）+ `protocol_endpoints`（协议 → 路径）
   - `ChannelMeta`（`catalog.go:26`）增加 `UpstreamProtocol`、`DefaultProtocol`、`ProtocolEndpoints`
   - catalog 加载 SQL（`catalog.go:506`）补 `a.upstream_protocol`
2. **裁决层**：`EffectiveUpstreamFormat`（`relay/relaykit_bridge/route.go:34`）插入第 0 步
   ```go
   // 原生协议命中 → 直连；否则回落主协议（默认 openai_chat）
   if p := info.ChannelMeta.DirectProtocol(info.InboundFormat); p != "" {
       return p
   }
   if p := info.ChannelMeta.MainProtocol(); p != "" {
       return p
   }
   // 以下为存量逻辑（渠道类型推导 / multinative / 六家硬编码），保持不变
   ```
   `MainProtocol()` = 模型 `upstream_protocol` → 渠道 `default_protocol` → 空（返回空串表示交回存量逻辑）。
3. **端点层**：端点包装器 `relay/channel/protoendpoint`（仿 `multinative.Adaptor` 委托模式）
   - `GetRequestURL` → 按目标协议查 `protocol_endpoints`：`default` 用内置模板、`path` 拼 base、`url` 直用；填 `{model}`/`{method}`
   - `SetupRequestHeader` → 按端点 `auth` 选鉴权头 + 补协议必须头（claude 补 `anthropic-version`、透传 `anthropic-beta`）
   - `ConvertRequest` / `DoResponse` → 委托**目标协议**的原生 adaptor（不是渠道 type 的 adaptor）
   - 未配 `protocol_endpoints` 的渠道：不包装，走原 adaptor（存量零影响）
4. **直连判定**：`inboundMatchesChannelNative`（`relay/handler/passthrough.go`）补「入站格式已配置端点 ⇒ 视为原生匹配」
5. **接线点共八处，分两套注册表**：`channel.GetAdaptor` 四处（`relay_handler.go:930`、`responses_lifecycle.go:45`、`realtime_handler.go:257`、`internal/logic/task/sync_image_worker.go:577`）+ `taskchannel.GetAdaptor` 四处（`relay/handler/task_handler.go:241`、`internal/logic/task/async_provider.go:377`、`async_polling.go:395/434`）。漏任何一处都会出现「端点对了、体转错了」
6. **裁决逻辑收敛为单一函数（可维护性硬性验收项）**：现状同一判定散在三处——`route.go`（EffectiveUpstreamFormat）、`passthrough.go`（inboundMatchesChannelNative）、`openai/adaptor.go:60-69`（URL 兜底）——各自维护重叠口径。新链必须收敛为一个函数/方法，三处消费同一结果；配套矩阵守卫测试扩展（`matrix_guard_test.go`：断言「判协议 = 选端点 = 透传判定」三者一致，且 protoendpoint 包装路径下 `GetRequestURL` 产出配置端点——沿用旧端点设计稿 §9.2 的断言集）
7. **`default_protocol` / `protocol_endpoints` 的渠道类型准入**：MainProtocol 非空会短路存量逻辑，包括 Vertex 按模型名二分（`provider_format.go`）与六家 Claude 端点推导。保存时限制可配置的渠道类型（白名单：41/42、openai 兼容类、自定义类型；Vertex / 六家 / claude / gemini 原生类型禁止或强警告）
8. **`chat_via_responses` / `supports_responses` 收编**：§3.3.7（迁移规则 6 + 6 处消费点切换 + corpus 等价性回归）

**两个必须明确的语义**：

- 配置了 `upstream_protocol` 后，`inbound != upstream` 仍走转换矩阵（chat 入站 → claude 上游是合法组合）。要直连必须入站协议与配置一致，这不是 bug，而是「强制该模型用原生协议」的代价。
- **目标协议未配置端点 ⇒ 该渠道视为不支持该协议，排除候选**。不要回落成「猜一个默认路径」——那会把配置错误变成上游 404，再由 `ModelFatal` 熔断，表现为「渠道健康但模型不可用」，最难排查。

### 4.4 P3 · 故障隔离（8-12 人日，P1 上线后必要治理）

合并渠道最大的副作用是**故障域放大**，必须在 P1 后尽快处理：

| 问题 | 现状 | 改法 |
|---|---|---|
| 自动禁用按渠道 | `internal/dispatchadapter/maintenance.go:153` 用 `agg.ChannelRt.FirstOpenedMs`（首个模型读值）判定，阈值到了就禁用整渠道 | `channelHealthAggregate` 增加 `AllModelsOpen`，判据改为「全部启用模型都 OPEN」；或引入 `Breaker.AutoDisableScope` 配置 |
| 渠道级熔断 | `internal/dispatchadapter/state_redis.go:366 luaBreakerOutcome`，`classCode=1`（ChannelFatal，含余额不足/401）直接开 `breaker:<ch>` | 引入 `breaker_scope=model`：聚合渠道下 ChannelFatal 只开模型级；或「同窗口 ≥N 个不同模型都致命」才开渠道级 |
| 凭证耗尽升级 | 勘误：`classify.go:18` 是 FSM 语义（凭证错误不写熔断/健康，「升级」= 无备用 Key 时 DecisionFailover）；真正直达渠道级熔断的是 `ErrorCodeChannelNoAvailableKey` 等错误码（`classify.go:100-104`） | 多 Key 后：错误码分类处先确认 `alternateKeyAvailable`，有备用 Key 时降为轮换而非渠道 fatal，否则「一个分组欠费」升级成整渠道熔断 |
| 渠道测试恢复 | `MarkChannelRecovered` 只复位渠道级；`internal/logic/task/channel_auto_test_cron.go` 按单 `test_model` 探测 | 多协议渠道按 Key/协议抽样探测，避免「测通一条就恢复整渠道」 |

**P3 建议拆两步**：P3a 只改自动禁用判据 + 凭证升级路径（1-2 人日，风险低）；P3b 改熔断作用域（Lua 脚本，7-10 人日，需灰度）。

**健康分展示口径**：`chn_health_scores` 唯一约束 `(channel_id)`，聚合均值。合并渠道后一个分组挂了会摊薄成 70-80 分，列表页看不出是谁的问题。**勘误**：`chn_health_snapshots` 并没有 `model_detail` 列（全迁移零命中，快照是渠道级聚合）——「趋势按模型筛选」需要先加列 + 改快照写入，S2 据此拆为 S2a/S2b。不做 Key 级健康分桶（与 §3.4.8 一致），改为：

- 列表页保留渠道聚合分 + 已有 `WorstModel / WorstModelScore`
- 新增 `WorstKeyName`：基于 `chn_error_events.channel_key_id` 近期错误率**近似**（错误侧归因）——没有 per-key 健康样本，「按 key 取最低健康分」不成立
- S2a（展示）：上述两项，1 人日；S2b（可选）：`chn_health_snapshots` 加 `model_detail` JSONB + 快照写入改造，详情页趋势按模型筛选，1-2 人日

**不建议加 protocol 维度**：`health:<ch>:<model>` 扩成 `health:<ch>:<model>:<proto>` 会让 Redis key 数量 ×4，健康快照、展示、清理全部要跟着改。收益有限——一个模型通常只有一个主协议，`native_protocols` 里的例外协议样本量不足以单独形成统计。先用 `chn_error_events` 的 relay_mode 字段观测，数据证明确有必要再做。

### 4.5 调度面影响评估：选择 / 健康 / 亲和

| 模块 | 要不要改 | 改动量 | 说明 |
|---|---|---|---|
| 渠道选择（打分 + HRW + 租约） | 少量 | 2 人日 | 打分公式不动，只改候选集来源 |
| 健康度（EWMA / 熔断 / 自动禁用） | **必须改** | 5-8 人日 | 见 §4.4，故障域是唯一真风险 |
| 亲和性（会话绑定） | 几乎不改 | 0.5 人日 | 绑定粒度是 channel，不需要动 |
| 可观测性（日志/事件加 key_id） | 建议改 | 1-2 人日 | 否则合并后无法定责到 Key |

#### 4.5.1 渠道选择：只改候选集，不改算法

现状：候选粒度为 `(channel, model)`，`buildCandidates`（`coordinator.go:357`）排除熔断/已失败/零 tier 后打分，`PickHRW` 选一个，`pickKey` 在渠道内取凭证。

| 改动 | 位置 | 说明 |
|---|---|---|
| Key 按模型过滤 | `catalog.go:516` | 见 §4.2，`KeyIDs` 来源从 channel 级改为 `(channel, model)` 级 |
| 空 Key 集合的行不进快照 | `catalog.go` Rebuild | 否则该模型在这个渠道上会进入候选，选中后 `pickKey` 返回 false，白跑一轮（`coordinator.go:317-323` 会 roundExclude 重选，不出错但浪费且污染 `NoChannelDiag.Snapshot` 计数） |
| protoFactor 数据源改为「模型能否原生承接」 | `score.go` / `policy.go` | 见下 |

**protoFactor 的语义升级（重要但不复杂）**：现在 `ProtoPreference` 是请求级的（responses / chat / any 三档，`relay_handler.go:1652-1660`），由 `protoPreference(relayMode)` 决定；调分看 `SupportsResponses / ChatViaResponses`——勘误：这两个字段实为**渠道×模型级**（chn_abilities 列，catalog 按模型行展开），判据本来就是行级，NativeMatch 改造比预想更自然。新方案下「能否原生承接」变成**模型级**属性（`native_protocols` 是否含入站协议），而一个请求只有一个模型，所以可以在 catalog 行上直接算出一个布尔 `NativeMatch`：

```
NativeMatch = 入站协议 ∈ 模型 native_protocols 且 该协议端点已配
```

调度核心仍是原来的乘数（偏好 +20% / 降权 -20%），只是判据从「渠道类型推断」换成「catalog 行上的确定值」。这样 `ProtoPreference` 可以从两档扩展为"命中/未命中"，不需要给调度核心加新概念。

**Key 不参与渠道间打分**：不能因为某渠道 Key 多就权重高。Key 是渠道内凭证，只影响 `pickKey` 的可用性，不影响渠道选择。

#### 4.5.2 亲和性：现状是一张死表 + 一个 Redis 绑定

先澄清一个容易误判的事实：**`chn_channel_affinities` 表已无业务代码引用**（只有 dao/entity 生成文件）。真正的亲和是：

```
Redis  dispatch:v1:bind:<sessionKey> → channelID
写入    chooseFrom 选中后 SetBinding（coordinator.go:437）
读取    GetBinding 命中且渠道合格 → ReasonBind（coordinator.go:418-431）
```

绑定守卫判据：`Weight > 0 && Breakdown.Health >= KeepHealthMin && rawHeadroom >= KeepHeadroomMin`，不合格则重跑 HRW 重绑。

结论：**几乎不用改**，原因有三：

1. **绑定粒度是 channel，不含 key**——这正是多 Key 场景下正确的选择。若绑到 key，一个 key 冷却就会打断会话亲和，反而更差。
2. **Key 全冷却不会卡死**：`pickKey` 失败时 `selectChannel` 会 `roundExcluded` 并重选（`coordinator.go:317-323`），最终重绑到别的渠道。行为正确，只是多一轮循环。
3. **sessionKey 已含模型**：`makeSessionKey` 哈希材料是 `tenant|model|source|raw`（`session.go:105`），模型级隔离天然成立，合并渠道不会让不同模型的会话互相污染。

唯一需要处理的是**存量绑定失效**：合并时旧渠道被停用，Redis 里指向旧 channelID 的绑定会命中不到候选（`chooseFrom` 找不到 `sc.ID == boundID`）→ 自动走 HRW 重绑。这是预期行为，不需要迁移 Redis。但要在运维手册里写明「合并后首轮请求会出现一次亲和重分布」。

需要同步的只有一处语义说明：合并前「绑定 claude 渠道 ⇒ 不会走 gemini 分组」的**渠道级隔离**，合并后变成**模型级隔离**（靠 Key 的模型范围）。安全等级不变，但排障时要理解这个变化。

#### 4.5.3 可观测性缺口：日志里没有渠道 Key ID

`bil_usage_logs` 与 `chn_error_events` 只有渠道粒度字段，`aud_request_logs` 连 `channel_id` 都没有。合并渠道后，5 个分组 Key 共用一个 `channel_id`，出问题无法定位是哪个 Key。

**勘误**：`UsageRecord` / `AuditRecord` 目前**没有** KeyID 字段——只有 `ChannelSelection.KeyID`（`relay/common/provider.go:121`，`ForwardingTrace.SchedulerDecision.KeyID` 同源）。S3 不是「补一列」，要打通 selection → UsageRecord → `buildUsageLogDO`（`provider.go:370`）的传递链。

| 表 | 增加字段 | 用途 |
|---|---|---|
| `chn_error_events` | `channel_key_id BIGINT DEFAULT 0` | 排障第一现场：哪个分组 key 报的错 |
| `bil_usage_logs` | `channel_key_id BIGINT DEFAULT 0` | 用量与成本按 Key 归因（哪个分组消耗多少）；首期不建索引，有按 Key 报表需求再加 |
| `aud_request_logs` | ——（**后置/不做**） | 勘误：该表没有 `channel_id`，孤立的 channel_key_id 无法归因（Key 删除后更甚）。要么先补 channel_id（体积大、收益存疑），要么维持不做；首期只做上面两张表 |

写入点：`ChannelSelection.KeyID` 已就位（`MaterializeSelection` 回填），缺口在 selection → `UsageRecord` → `buildUsageLogDO` 的传递（见上勘误），补齐后落库只需加一列。改动量小、价值高，建议随 P1 一起做。

### 4.6 自动探测机制（`channel_auto_test_cron`）的改造

#### 4.6.1 现状事实

| 事实 | 位置 |
|---|---|
| 频率默认 5 分钟，开关默认开 | `internal/logic/common/settings_registry.go:217-219` `channel_auto_test_enabled` / `channel_auto_test_interval_minutes` |
| 只探测 `status='active'` 且 `test_model` 非空的渠道 | `internal/logic/task/channel_auto_test_cron.go:27-31` |
| 每渠道只发**一次**请求，模型用 `test_model` | `internal/logic/admin/channel_testing.go:48-54` |
| 请求按**渠道 type** 分发，41/42 落 `default → testOpenAI`，只覆盖 chat | `internal/logic/admin/channel_test_request.go:19-34` |
| 取 Key 用 `OrderAsc("last_used_at").Limit(1)` | `internal/logic/admin/channel_testing.go:87-88` |
| 结果只上报 `(channelID, model)`，`KeyID=0` | `internal/dispatchadapter/wire.go:94-104`（`dispatch.Outcome.KeyID` 字段已预留未赋值，`relaykit/dispatch/types.go:157`，接线即可） |
| 探测失败用 `ErrClassTransient`，**同时推动渠道级与模型级熔断**（跳过 EWMA 衰减，但熔断窗口照常计数） | `internal/dispatchadapter/state_redis.go:355-369` |
| 自动禁用写 `status='disabled' + auto_disabled=1` | `internal/dispatchadapter/maintenance.go:282-286` |
| 自动禁用后**永不再被探测**（只查 active），只能人工启用 | `internal/logic/task/channel_auto_test_cron.go:28` |

#### 4.6.2 多 Key / 多协议下的三处失效

**失效 1：会测到备 Key，并把备 Key 的故障记到渠道头上**

`OrderAsc("last_used_at")` 在单 Key 时等价于「取唯一的 Key」，多 Key 后变成**轮转探测最久未用的 Key**。后果：

- 备 Key 欠费/过期 → 探测失败 → 推动渠道级熔断 → 主 Key 正常也被拖下水
- 主 Key 已挂 → 恰好测到备 Key 成功 → 渠道看起来健康，真实故障被掩盖

这类错误没有日志能直接看出来（探测日志只记模型和错误，不记 keyID）。

**失效 2：只覆盖 chat，其它端点坏了永远发现不了**

`sendTestRequest` 按 `channel.Type` 分支；41/42 走 `default → testOpenAI`。配了 messages / gemini / responses 端点的渠道，这些端点从未被探测过。运营看到「渠道健康、探测通过」，但 Claude Code 用户的 messages 请求一直在 404。

**失效 3：探测失败会同时写渠道级熔断**

`ReportProbeOutcome` → `ReportOutcome(Class=Transient)` → `luaBreakerOutcome` 同时更新 `breaker:<ch>` 与 `breaker:<ch>:<model>`。一条协议链路探测失败就会把整渠道推向熔断——这正是合并渠道后最怕的那类误伤。

#### 4.6.3 改造方案：三级，不做全矩阵

探测的目标是「回答渠道是否还有活性」，不是「验证每个 key × 协议 × 模型」。全矩阵在 5 Key × 5 协议 × 50 模型下是 1250 次请求/轮，不可行。

| 级别 | 内容 | 频率 | 结论归因 |
|---|---|---|---|
| **L1 渠道活性**（保留） | 主 Key + `test_model`（chat） | 每渠道 1 次/轮 | `(channel, test_model)` |
| **L2 端点活性**（新增） | 渠道配了几个协议端点就各测 1 次，每次用该协议下的代表模型 | 端点数十次/轮，只在 L1 成功后执行 | `(channel, 代表模型)` |
| **L3 Key 活性**（不做） | — | — | 已定：备用 Key 不探测 |

具体改动：

| # | 改动 | 位置 | 说明 |
|---|---|---|---|
| 1 | Key 选取改为「按 priority 取主 Key」 | `channel_testing.go:87` | `OrderAsc("priority DESC, id ASC")`，与调度选 Key 同源；新增可选参数 `key_id` 用于手动指定探测某个 Key |
| 2 | 探测失败不再写渠道级熔断 | `wire.go:99` | 新增 `Outcome.Probe=true` 时的熔断作用域参数：只写模型级 key，不写渠道级 |
| 3 | 新增端点探测循环 | `channel_auto_test_cron.go` | 读 `settings.protocol_endpoints`，对每个已配置协议取一个代表模型，逐协议发一次最小请求 |
| 4 | 代表模型选取 | 新函数 | **必须限定「本次探测所用 Key 的 key_models」**（否则拿 A 分组的代表模型配 B 分组的 Key → 404 误报）；该集合内按 `upstream_protocol` 分组取第一个 enabled；Key 无 key_models（通配）时回落到 `abilities.native_protocols` 含该协议的模型；都没有则跳过该端点 |
| 5 | 探测请求按端点构造 | `channel_test_request.go` | 现有 `sendTestRequest(type)` 增加 `(protocol, endpointURL)` 参数：messages 用 `testClaude` 打配置端点，gemini 用 `testGemini`，responses 走 `/v1/responses` 最小体 |
| 6 | 端点探测独立开关 | `settings_registry.go` | `channel_endpoint_probe_enabled`（默认 false，观察期先关） |

**L2 的预算控制**：5 个端点 × 每 5 分钟 = 5 次额外请求，对小上游无感；对大渠道（几十个）建议改为「每轮轮转 1-2 个端点」，用 `endpoint_probe_cursor` 轮转，避免一轮打满。

**L2 失败的处理**：只写模型级熔断 + 记 `chn_error_events`（带 `channel_key_id` 与 protocol），**不触发自动禁用**。端点级故障是局部问题，禁用整渠道是过度反应。

#### 4.6.4 自动禁用的自动恢复（已定：做）

现状的闭环是断的：`autoDisableChannel` 把 `status` 改成 `disabled`，而探测只查 `active` → **一旦自动禁用，系统再也不会自己探测它**。

**状态字段**（迁移已含）：

| 字段 | 用途 |
|---|---|
| `auto_disabled_at` | 何时被自动禁用（决定首次探测时机，不受 `updated_at` 被其他编辑刷新干扰） |
| `auto_recover_attempts` | 累计恢复尝试次数，达上限后停止自动恢复转人工 |
| `auto_recover_next_at` | 下次允许探测的时间（指数退避） |
| `last_recovered_at` | 恢复成功时刻；「稳定 24h 清零 attempts」的计时锚点（核查新增：`updated_at` 会被任意编辑刷新、`auto_disabled_at` 恢复时置 NULL，都不能当锚点） |

**恢复流程**（独立 cron，默认 1 分钟一轮；与现有 5 分钟探测 cron 分开，避免互相拖慢）：

```
扫描：SELECT id, name FROM chn_channels
      WHERE auto_disabled = 1 AND status = 'disabled'
        AND auto_recover_attempts < 5
        AND (auto_recover_next_at IS NULL OR auto_recover_next_at <= now())
        AND auto_disabled_at <= now() - interval '10 minutes'   -- 禁用后先冷静 10 分钟

对每个渠道：
  ① 用主 Key（priority 最高的 active Key）+ test_model 发一次最小请求
  ② 成功：
       status='active', auto_disabled=0, auto_disabled_at=NULL
       auto_recover_attempts++            -- 不清零，防抖动死循环
       auto_recover_next_at=NULL
       MarkChannelRecovered(id)           -- 复位渠道级熔断 + 开 10 分钟爬坡窗口
       发通知 channel_auto_recovered
  ③ 失败：
       auto_recover_attempts++
       auto_recover_next_at = now() + backoff(attempts)   -- 5 / 15 / 30 / 60 / 120 分钟
       若 attempts 达到 5：标记「停止自动恢复」，发通知要求人工介入
```

**为什么恢复成功也不清零 `attempts`**：否则会出现「探测通过 → 放流量 → 真实流量失败 → 再次熔断禁用 → 再探测通过」的无限循环，每轮都会给线上注入一批失败请求。累计到 5 次转人工是必要的止损。

`attempts` 的清零时机：以 `last_recovered_at` 为锚点——恢复成功时写入，`last_recovered_at <= now() - 24h` 且期间未再触发自动禁用 → 由维护 cron 清零（此时证明它真的好了）。不能用 `updated_at`（任意编辑都刷新）、也不能用 `auto_disabled_at`（恢复时已置 NULL）。

**人工停用互斥（必须做，否则 cron 会和运营打架）**：恢复 cron 扫的是 `auto_disabled=1 AND status='disabled'`。管理员手动停用一个曾被自动禁用的渠道时，必须同时置 `auto_disabled=0`（管理后台的停用动作与 `autoDisableChannel` 的写库要区分来源），否则 cron 到点会把运营刻意停掉的渠道重新拉起。

**与爬坡的配合（勘误修正）**：`MarkChannelRecovered` 开启的爬坡窗口默认 **120 秒**（`relaykit/dispatch/policy.go` `Ramp.WindowSeconds`），恢复初期只按比例放量；10 分钟是 `AutoDisableAfterSeconds` 默认值与新渠道爬坡窗（`catalog.go rampNewChannelWindow`）。自动恢复的保护 = 10 分钟冷静期（扫描条件）+ 120 秒爬坡（复位后），两者作用不同，不要混写。

**首次探测的时机**：禁用后先等 10 分钟。上游欠费/限流类故障通常需要人工处理，10 分钟内反复探测没有意义；而瞬时故障（上游 5xx 抖动）10 分钟也足够恢复。

#### 4.6.5 工作量

| 项 | 人日 |
|---|---|
| 改动 1-2（主 Key + 归因分流，含 `Outcome.KeyID` 接线） | 1 |
| 改动 3-5（端点探测 + 代表模型 + 请求构造，代表模型限定主 Key 集合） | 2-3 |
| 自动恢复（cron + 退避 + 通知 + 清理 + 人工停用互斥 + last_recovered_at 锚点） | 1.5-2 |
| 合计 | **4.5-6** |

## 5. 兼容性与存量迁移

### 5.1 零行为变更保证

| 场景 | 行为 |
|---|---|
| 单 Key + 无 `key_models` 记录 | Key 服务全部模型，`pickKey` 结果与改造前一致 |
| 未配 `upstream_protocol` | `EffectiveUpstreamFormat` 走原逻辑 |
| 未配 `protocol_endpoints` | URL 构建不变 |
| 健康分/熔断/租户 scope/历史日志 | `channel_id` 语义未变，无需迁移 |
| 管理后台保存渠道（P2 上线前的窗口期） | settings 走 merge 保留未知字段（§4.1），迁移写入的 `default_protocol` / `protocol_endpoints` 不丢失 |
| 41/42 渠道与 `supports_responses` / `chat_via_responses` 渠道 | **有意的行为变更**（§5.3 / §3.3.7），不在「零变更」范围内，上线前按 §5.3 两项预检确认 |

### 5.2 存量重复渠道合并（运维手册）

以「零栈-claude / 零栈-gemini / 零栈-claude稳定F5」为例：

1. **建新渠道**：`type=41 (New API)`，`base_url` 取三条中任意一条（应完全相同），`tier/weight/max_concurrency` 取主要流量的那条
2. **合并模型目录**：三条渠道 `chn_abilities` 求并集写入新渠道；同名模型的 `cost_ratio` 取一致值（不一致先确认哪个是对的）
3. **建多 Key**：每个分组 Key 一条记录，各自绑定 `key_models`
4. **灰度**：新渠道 `tier=secondary`、旧渠道保持 `primary`，观察 N 天
5. **切换**：新渠道升 `primary`，旧渠道改名 `已合并-零栈-claude` 并置 `disabled`
6. **保留**：旧渠道不删除，历史 `bil_usage_logs.channel_id` / `chn_error_events.channel_id` / `aud_request_logs`（经 request_id 关联）保持可追溯
7. **同步租户渠道范围（核查新增，漏了这步受限租户直接无可用渠道）**：`mdl_tenant_models.channel_scope` 与 `tnt_tenants.default_channel_scope` 存的是 channel id 数组，清理触发器 `cleanup_channel_references` 只在 **DELETE** 时生效——停用旧渠道既不清 scope、也不会自动把新渠道加进去。必须把新渠道 id 并入所有引用旧 id 的 scope

> 注意：删除渠道会触发 `cleanup_channel_references` 触发器清空租户 `channel_scope`，且历史日志的 `channel_id` 无外键会悬空。停用而非删除是刻意选择。
>
> **HRW 全局重分布（预期行为，写入观察口径）**：新渠道进入候选集会改变所有相关模型的 HRW 环分配——灰度不只是新旧渠道之间的切换，**其他渠道的流量也会小幅重排**。观察期指标要把这部分移动算进去，不要误判为故障。

### 5.3 存量 41/42 渠道的基线行为（改造前必须对齐）

`type=41 (New API)` / `type=42 (Sub2API)` **不是「OpenAI 兼容」类型，是「多协议原生透传」类型**。`registry.go:87-88` 把两者映射到 `multinative.Adaptor`，行为如下：

| 入站 | 委托的 adaptor | 上游路径 | 鉴权头 |
|---|---|---|---|
| chat | `openai` | `{base}/v1/chat/completions` | `Authorization: Bearer` |
| messages | `claude` | `{base}/v1/messages` | `x-api-key` + `anthropic-version` |
| gemini | `gemini` | `{base}/v1beta/models/{model}:generateContent` | `x-goog-api-key` |
| responses | `openai` | 见下 | `Authorization: Bearer` |

三个必须知道的事实：

1. **responses 不是无条件直连**。`EffectiveUpstreamFormat`（`route.go:61`）的 multinative 分支只覆盖 OpenAI / Claude / Gemini 三种格式；responses 入站只有在 `UpstreamSpeaksResponses()`（= `supports_responses || chat_via_responses`）为 true 时才走 `/v1/responses`，否则**转成 chat**。
2. **base_url 归一化回落 `/v1`**：41/42 未登记在 `providerStrippableSuffixes`（`relay/helper/baseurl.go:15`），走默认规则 `["/v1"]`。所以填 `https://x.com/v1` 会剥成 `https://x.com`，再拼各协议路径——这是正确的；填 `https://x.com/openai/v1` 会剥成 `https://x.com/openai`，也正确。
3. **没有内置默认地址**：`defaultProviderURLs` 里没有 41/42，创建时必须手填域名。

**等价关系**：存量 41/42 = 新方案的 `default_protocol=auto` + 所有模型 `native_protocols=[openai_chat, claude_messages, gemini]`。

**鉴权隐患（现存问题，不是重构引入）**：messages 入站时委托 `claude.Adaptor`，鉴权头是 `x-api-key`（`relay/channel/claude/adaptor.go:62`）。多数 New API 部署同时接受 `x-api-key` 与 `Bearer`，但只认 `Bearer` 的部署会在 messages 入站时 401，而 chat 入站正常——这类故障极难定位。新方案的端点 `auth` 字段正好可以解决它：给该端点配 `auth: bearer` 即可。

**存量迁移（已定：一起迁到 `openai_chat`）**：迁移脚本第 5 条把 `type in (41,42)` 的 `settings.default_protocol` 统一写成 `openai_chat`，第 6 条把 `supports_responses=true` 的模型派生为 `native_protocols=['responses']`。

这是**有意的行为变更**，不是"零变更"：

| 入站 | 迁移前（multinative） | 迁移后（default=chat） |
|---|---|---|
| chat | 直连 chat | 直连 chat（不变） |
| messages | 直连 `/v1/messages` | **转 chat**（除非模型勾了 `claude_messages`） |
| gemini | 直连 `/v1beta/...` | 转 chat（除非模型勾了 `gemini`） |
| responses（带 `previous_response_id`） | `supports_responses=true` 时直连 | 规则 6 保住，仍直连 |

**上线前必做**：统计存量 41/42 渠道的协议流量分布。`aud_request_logs` 没有 `channel_id`，用 `bil_usage_logs`（有 `channel_id` + `relay_mode`）：

```sql
SELECT channel_id, relay_mode, COUNT(*) AS calls, SUM(total_cost) AS cost
FROM bil_usage_logs
WHERE created_at > now() - interval '7 days'
  AND channel_id IN (SELECT id FROM chn_channels WHERE type IN (41, 42))
GROUP BY channel_id, relay_mode
ORDER BY channel_id, calls DESC;
```

若某渠道 `relay_mode` 里 messages 占比高且金额可观，说明有 Claude Code 类用户，必须为对应 claude 模型批量勾 `claude_messages`（提供「按模型名前缀批量勾选」的操作），否则会从原生直连静默退化为转换——不报错，但 thinking 块、cache 控制等特性会丢失。

**补充（chat 桥接在 relay_mode 统计里不可见）**：`bil_usage_logs.relay_mode` 记录的是入站 mode，`chat_via_responses` 的桥接流量混在 chat 里，上面的 SQL 看不出来。必须直接查配置面：

```sql
SELECT c.id, c.name, c.type,
       count(*) FILTER (WHERE a.supports_responses) AS supports_resp_models,
       count(*) FILTER (WHERE a.chat_via_responses) AS chat_via_resp_models
FROM chn_abilities a
JOIN chn_channels c ON c.id = a.channel_id
WHERE a.supports_responses OR a.chat_via_responses
GROUP BY c.id, c.name, c.type
ORDER BY c.id;
```

结果非空的渠道全部在 §3.3.7 收编范围内，上线前逐一确认迁移规则 6a/6b/6c 的派生符合预期——特别是 Codex 类渠道：chat 桥是它的主通路，`upstream_protocol='responses'` 派生错 = 客户端全体报错。

代码实现上仍要求「显式配置优先、空值回落到存量逻辑」，这样迁移脚本是唯一的行为变更源，可以灰度（先迁一个渠道验证，再全量）。

## 6. 风险清单

| # | 风险 | 影响 | 缓解 |
|---|---|---|---|
| 1 | 故障域放大 | 一个分组欠费/401 拖垮同渠道其他协议模型 | P3a 必须先于 P1 上线或同批上线 |
| 2 | 健康分口径变糊 | `chn_health_scores` 唯一约束 `(channel_id)`，均值聚合；一条协议链路差会拉低整体分 | 列表页已有 `WorstModel/WorstModelScore`，补「渠道×模型」视图 |
| 3 | Key 冷却误判 | 冷却按 keyID 打标，全部 Key 冷却 = 整渠道不可用（`ChannelDetailRes.KeyCooldownRemaining` 已提示） | Key 列表逐行展示冷却剩余；提供单 Key 重置 |
| 4 | 模型目录双源漂移 | `abilities` 与 `key_models` 不一致导致「调度选中但上游 404」 | 保存时子集校验 + 渠道测试按 Key×模型探测 |
| 5 | 租户渠道范围失真 | `mdl_tenant_models.channel_scope` 存 channel id，合并后「只看 claude 渠道」变成整渠道可用 | 若该租户场景存在，scope 需下沉到 key/模型（另立需求） |
| 6 | 换 Key 覆盖全表 | `UpdateChannel` 的 `api_key` 分支 `Where("channel_id")` 更新所有行 | P0 必须收窄到 key_id |
| 7 | 任务链路 Key 漂移 | 提交用调度 keyID，轮询/产物下载各取任意 Key → 上游 404「任务不存在」、任务误判失败 | P1：任务受理持久化 `channel_key_id`，轮询/产物优先按它取（§4.2） |
| 8 | P0-P1 窗口期 | 迁移落地后可建多 Key 但无模型过滤，分组型上游错配 404 | P0+P1 同版本发布（§4.1 发布约束） |
| 9 | settings 覆盖丢失 | P2 上线前管理后台整体覆盖 settings，清掉迁移写入的 `default_protocol` | 保存改 merge 保留未知字段（§4.1） |
| 10 | catalog 失效风暴 | 批量 Key 维护/自动采集逐条写库，每次触发全实例全量重建 + pub/sub 广播 | 写合并防抖 1-2s、自动采集按渠道批处理（§11 红线 1） |
| 11 | 迁移不可逆 | 多 Key 行存在后 Down 无法恢复唯一索引 | Down 明示取舍：只回收新列新表，重建普通索引（§3.1） |

## 7. 工作量

| 期 | 内容 | 人日（单人，含自测，不含联调） |
|---|------|------|
| P0 | 解除单 Key + Key 管理面 + 换 Key 语义收窄 + settings merge + 详情接口多 Key 化 | 2.5-3.5 |
| P1 | Key×模型绑定 + 调度过滤 + 模型拉取按 Key + **任务链路 Key 归一（§4.2）** + 前端分配 | 9-12 |
| P1+ | 可选：Key 保存后自动采集模型清单 + 上游名预匹配（§3.4.6.1-2） | +1 |
| P2 | 模型级上游协议 + 端点包装器 + 裁决收敛单函数 + **chat_via_responses 收编（§3.3.7 P2a/P2b）** | 10-13 |
| P3a | 自动禁用判据 + 凭证升级路径 | 1-2 |
| P3b | 熔断作用域（Lua + 灰度；注意改的是 `internal/dispatchadapter`，不是 relaykit） | 7-10 |
| S1 | 调度面：catalog 空 Key 行过滤 + protoFactor 数据源 | 2 |
| S2a | 健康分展示口径（WorstKeyName 错误侧近似） | 1 |
| S2b | 可选：chn_health_snapshots 加 model_detail + 趋势按模型筛选（勘误：该列现不存在） | 1-2 |
| S3 | 可观测性：chn_error_events + bil_usage_logs 加 `channel_key_id`，打通 selection→UsageRecord 传递链（aud_request_logs 后置不做） | 1.5-2.5 |
| S4 | 自动探测：主 Key 选取 + 归因分流 + 端点探测 + 自动恢复（§4.6，含人工停用互斥与 last_recovered_at 锚点） | 5-6.5 |
| S5 | ModelFatal 先换 Key 再熔断 + Key 来源标记（§3.4.8） | 1-2 |
| F | 管理后台交互重构（§10：列表 / 向导 / Key 分组清单 / 模型目录 / 端点面板） | 12-15 |
| F-min | 可选：前端最小可用集（Key 分组清单 + 模型映射行内编辑 + 模型目录），不含合并对比页、批量映射、拖拽排序 | 6-8 |
| — | 存量渠道合并（运维，非开发；含租户 scope 同步，§5.2 第 7 步） | 0.5-1 |

- **只解决「必须建多个渠道」** → P0 + P1（含任务链路）+ P3a + S1 + S3 + S4 + S5 ≈ **22-31 人日**（后端）
- **再加「同渠道内模型走不同原生协议」+ chat_via_responses 收编** → +P2 ≈ **32-44 人日**
- **彻底故障隔离** → +P3b ≈ **39-54 人日**
- **前端另计** 12-15 人日（或最小可用集 6-8），可与后端并行；但 P1 落地前前端无法联调，实际排期按「后端 P1 完成 → 前端 F 开工」串行估算

## 8. 验收标准

1. 单渠道挂 3 个 Key，`claude-*` 只走 Key1/Key3，`gemini-*` 只走 Key2（`chn_error_events.channel_key_id` 可验证）
2. 禁用 Key1：`claude-*` 请求走 Key3；Key3 也禁用时返回「无可用渠道」，`gemini-*` 不受影响
3. Key1 返回 401：仅 Key1 进入冷却，同模型请求自动切 Key3
4. 存量单 Key 渠道：全量回归通过，行为与改造前一致
5. P3a 后：一个模型全挂不会禁用整渠道，其他模型继续服务
6. 某模型在该渠道无任何可用 Key 时，该渠道不出现在该模型的候选集中（`NoChannelDiag.Snapshot` 计数不虚高）
7. 会话亲和绑定在合并后自动重绑，不出现「绑定到无可用 Key 的渠道」死循环
8. 同一渠道两个 Key 分别报错，能在错误页按 Key 区分
9. 任务类渠道（任一 taskchannel）：提交、轮询、产物下载全程同一 `channel_key_id`（任务日志可验证）
10. `chat_via_responses` 收编后（P2a 灰度）：对存量桥接渠道做 corpus 回归，请求/响应/流式 usage 与改造前逐字节等价；P2b 删码以该回归通过为前置条件
11. 矩阵守卫测试扩展覆盖 protoendpoint 路径：「判协议 = 选端点 = 透传判定」三者一致，CI 常绿
12. 纯存量渠道（未启用任何新配置）：`EffectiveUpstreamFormat` / `canPassThrough` / `GetRequestURL` 全链路回归与改造前一致

## 9. 待决问题

1. **Key 选取策略（已定）**：同渠道内按 `priority` 降序、`id` 升序取第一个可用 Key；未填优先级即「第一个可用」。
   - 实现：`chn_channel_keys.priority` + catalog 排序，`pickKey`（`coordinator.go:464`）零改动
   - 同一请求内失败 → `rotateKey` 排除当前 Key 换下一个；跨请求回到最高优先级（除非它在冷却）
   - 不做 Key 级权重负载均衡。用户判断「同一模型落在两个 Key」是例外而非常态，主备语义足够；将来要分摊再加 `weight`，不影响表结构
   - **冷备风险**：低优先级 Key 长期无流量 → 健康分维持满分、额度耗尽与令牌过期不可见，主 Key 挂掉切过去可能立刻失败。已定**不做备用 Key 定期探测**，缓解方式改为：Key 列表展示 `last_used_at` 与 `last_error`（让"从没用过 / 上次报错"直接可见），并在主备切换时允许同请求内换 Key 重试一次
2. **存量 `type=41/42` 渠道（已定）**：迁移脚本统一写 `default_protocol=openai_chat`，并用 `supports_responses` 派生 `native_protocols` 保住 Codex。**Claude Code 需要人工补勾**，上线前按 `bil_usage_logs.relay_mode` 的流量分布确认。
3. **自动禁用后的恢复（已定）**：做自动恢复，见 §4.6.4（10 分钟冷静期 + 指数退避 + 5 次上限 + 爬坡）。
4. **租户渠道 scope 是否需要下沉**：若存在「某租户只能用 claude 渠道」的实际配置，合并会放宽权限，需要单独评估。
5. **`chat_via_responses` / `supports_responses`（已定）**：收编进 `upstream_protocol` / `native_protocols` 并移除，两步走（§3.3.7：P2a 派生可回滚 → P2b 删码），不采用「并存取或」——并存正是裁决顺序冲突的根源。
6. **性能红线（已定）**：热路径零新增开销；不做 per-Key 健康分/并发分；JSONB 只在 catalog 加载时解析一次；Key/KeyModels 写操作失效合并防抖（§11）。

## 10. 管理后台交互设计

### 10.1 设计原则

| 原则 | 含义 | 具体做法 |
|---|---|---|
| 默认极简 | 新增渠道只要「域名 + Key」 | 端点路径、协议、模型映射全部自动派生，不填也能跑 |
| 渐进披露 | 定制项收起来，不占主流程 | 所有高级项进折叠区 / 展开行 / 抽屉，默认收起 |
| 以 Key 组织 | 模型清单是 Key 的属性，不是渠道的属性 | 主视图按 Key 分组折叠，Key 下有什么模型就显示什么，不做矩阵勾选 |
| 事实与决策分离 | 拉取到的模型 ≠ 上架的模型 | 主视图只呈现事实（谁有什么），上架与定价在「模型目录」单独维护 |

### 10.2 页面结构

```
渠道列表
 ├─ 创建渠道（三步向导，Modal 或独立页）
 └─ 渠道详情
     ├─ 概览条：健康 / Key 数 / 上架模型数 / 端点状态
     ├─ 模型清单（主视图，默认 tab）——按 Key 分组
     │   ├─ Key 卡片（可折叠）：色点 + 名称 + 优先级 + 状态 + 模型数
     │   │   └─ 组内模型行：上游模型名 → 平台模型 / 上游协议 / 端点 / 停用 / 移除
     │   └─ 组间可拖拽排序，顺序即优先级
     ├─ 模型目录（决策层：上架开关、成本比例、来源 Key 汇总）
     ├─ 端点设置（折叠，默认收起）
     ├─ 健康趋势（保留现有一屏）
     └─ 调试日志（保留）
```

现有 4 个 Tab 保留，**「模型能力」升级为主视图并改为按 Key 分组**——因为模型清单本来就是「这个 Key 能看到什么」，用渠道级扁平表反而表达不了。上架与定价被拆到独立的「模型目录」tab，避免同一个字段在两处编辑。

原来的「基本信息」Tab 里的 Key 管理**不再是独立表格**：Key 就是主视图里的分组卡片，增删改直接卡片上做。

### 10.3 创建向导

| 步骤 | 字段 | 默认值 / 交互 |
|---|---|---|
| 1 基础信息 | 名称、供应商类型、API 域名、调度层级 | 类型选 `New API` 时端点全部默认；域名只填 host，placeholder 提示「不要带 /v1」 |
| 1 高级（折叠） | 端点路径、代理、并发上限、严格容量 | 「端点设置：5 项，均为默认路径」，展开才可改 |
| 2 凭证 | 每个 Key 一行：名称、密钥、优先级 | 默认给一行；「+ 添加 Key」；优先级默认 100/90/80 递减 |
| 3 模型拉取 | 按 Key 分组的上游模型列表 | 自动并发拉取，**拉取即全量写入**，不需要勾选；单 Key 失败只影响该组，可跳过 |

关键细节：

- **第 2 步的 Key 名称要引导填「分组语义」**（官方 / 逆向 / 稳定 F5），因为它就是后续主视图的**分组标题**
- 第 2 步依赖创建接口支持多 Key 入参（`ChannelCreateReq.keys`，§4.1）；该入参未上线前，向导先建单 Key、保存后在详情页补加
- **第 3 步可整步跳过**，详情页每张 Key 卡片都有「拉取模型」入口，不强制一次做完
- 第 3 步只需确认「这些模型是这些 Key 现在能拿到的」，不再提供逐个勾选——要排除某个模型，详情页里移除即可
- 创建成功后直接跳详情页并聚焦模型清单，而不是回列表（减少一次查找）
- 向导不做成多页路由，用单个 Modal + 步骤条（`ASteps`），中途关闭要提示「已填内容不会保存」

### 10.4 模型清单（主视图）：按 Key 分组

**一个 Key 一张折叠卡片，卡片顺序就是调度优先级**。组内直接列出该 Key 上游实际可用的模型，不提供任何「这个 Key 能不能发这个模型」的勾选——能发就是有这一行，发不了就没有。

卡片头信息：

| 元素 | 说明 |
|---|---|
| 拖拽手柄 | 上下拖动调整优先级，顺序直接映射 `priority`（越靠上越优先） |
| 色点 + 名称 | 色点贯穿整张卡片，与「模型目录」里的来源标记同色，便于跨视图对照 |
| 状态徽标 | `正常` / `冷却中 3m` / `已禁用` / `模型清单未知` |
| 模型数 | `24 个模型 · 18 个已上架`，点击展开/收起 |
| 最近使用 | hover 显示 `last_used_at` 与 `last_error` |
| 操作 | 拉取模型 / 编辑 Key / 删除 |

组内表格列（一行 = 该 Key 的一条 `key_models` 记录）：

| 列 | 类型 | 说明 |
|---|---|---|
| 上游模型名 | 等宽文本 | 上游 `/v1/models` 返回的原始名，如 `claude-opus-5-5-20250601` |
| → 平台模型 | 搜索选择器 | 映射目标；未映射时显示橙色「未映射」标签 |
| 协议 | Tag | 默认继承渠道 `default_protocol`，显示为灰字；只有例外时才变成可点的强调色 |
| 端点 | 文本 | 该协议实际落到的路径摘要，如 `/v1/messages`；点击跳到端点设置对应行 |
| 来源 | 小标签 | 当同一平台模型在其他 Key 下也存在时显示「另有 1 个来源」，hover 列出 Key 名 |
| 操作 | 图标按钮 | 停用（保留记录但不参与调度）、移除（删除记录） |

交互规则：

- **拉取即同步，不做勾选**：调 `/v1/models` 后新增的模型直接追加；上游已消失的模型**标灰但保留**（打「上游已移除」标），避免上游临时抖动把配置清空
- **移除是真的移除**：删掉 `key_models` 行。若这是该平台模型的最后一个来源，提示「`claude-opus-5-5` 将不再对外提供，渠道侧需要一并下架」
- **行内编辑即时保存**（PATCH 单字段），失败只回滚该单元格并 toast，不整表刷新
- **未映射的行置顶**（橙色左条），映射完自动落回按上游名分组的位置——这样「还有多少没映射」一眼可见
- **批量映射按钮**：按「剥离日期/版本后缀 → 精确命中 → 前缀匹配」预填平台模型，一次处理大部分；剩余少数手工指派
- **空态**：组内显示「该 Key 还没有拉取模型」+ 拉取按钮；若该 Key 拉取失败，显示错误原因 +「手动添加模型」入口
- **通配 Key**（无 key_models 记录 = 服务全部模型，§3.4.7）：卡片显示「全部模型（隐式）」徽标，不展开模型行；为它添加第一条模型记录时弹二次确认（「该 Key 将从服务全部模型收缩为仅所选模型」）
- **未映射行已可持久化**（`model_name=''` 占位行，§3.1）：置顶展示、映射完成（写入平台模型名）后自动落回正常排序，「上游已移除」标灰逻辑同样落在这批行上

**为什么不做矩阵**：矩阵把「Key 能不能发这个模型」当成一个可切换的布尔值，但实际上它由上游分组决定，运营切换它等于在撒谎——配了也发不通，只会在调度时 404。原文档的矩阵设计会让运营以为自己能「授权」某个 Key 服务某模型，这是错误的心智模型。

### 10.5 三列的编辑行为

组内表格只有三列真正需要动手，其余是展示。

**① 平台模型（映射）**

| 状态 | 表现 |
|---|---|
| 已映射 | 显示平台模型名 + 上游名下方的小字（若两者不同） |
| 未映射 | 橙色标签「未映射」，点击弹出搜索选择器 |
| 预匹配建议 | 选择器顶部置顶一条「建议：`claude-opus-5-5`（剥离版本后缀匹配）」，回车即采纳 |
| 无处可映射 | 选择器底部「+ 新建平台模型 `claude-opus-5-5-20250601`」，创建后自动选中 |

映射只决定「这一行归属哪个平台模型」，不改上游名——上游名就是列表里那串原始文本，来自 `/v1/models`，无需手工输入。只有上游名与平台名不同、且需要人工覆盖时，才在行展开里填 `upstream_model`（高级项，默认不出现）。

**② 协议**

默认状态是「继承：`openai_chat`」，显示为灰色不可编辑文本 + 一个小铅笔。点击铅笔才变成下拉：

| 选项 | 何时用 |
|---|---|
| 继承渠道默认 | 绝大多数情况 |
| `openai_chat` | 该分组的这个模型只能用 chat（如逆向分组） |
| `claude_messages` | 该分组支持原生 messages，需要保真 thinking / cache |
| `gemini` | Gemini 原生协议 |
| `responses` | 确认上游该端点能接这个模型（默认不选，见 §3.3.4） |

切换协议后，同行「端点」列立即变为对应协议的路径；若该协议未配置端点，行内红字「该渠道未配置 responses 端点」并阻止保存。

**③ 端点**

只读展示，点击跳转。理由：端点属于渠道级配置（一个协议一条路径），不应该在模型行上改成另一个值——否则会出现「同一个 Key 的同一个模型，两条记录打到不同端点」的不可解释状态。需要改路径就去端点面板改协议级配置。

例外：`mode=完整 URL` 的端点允许在行内「仅此模型」覆盖（用于个别模型确实挂在另一个路径的上游），这是高级功能，折叠在行尾「⋯」里。

### 10.6 模型目录（决策层）

主视图回答「谁能发什么」，这个 tab 回答「卖不卖、卖多少钱」。一张表，一行一个平台模型：

| 列 | 控件 | 说明 |
|---|---|---|
| 平台模型 | 文本（等宽） | 渠道对外提供的模型名 |
| 成本比例 | 数字，行内编辑 | `cost_ratio`，只影响调度打分，不影响计费（计费走 `mdl_pricing`） |
| 上架 | Switch | 控制 `abilities.enabled`；关闭时该行主视图所有相关行转灰 |
| 来源 | 色点组 | 有几个 Key 提供它，点色点跳到主视图对应卡片 |
| 状态 | 标签 | `正常` / `无 Key 服务`（红）/ `待定价`（黄） |

规则：

- **`cost_ratio` 与 `enabled` 只在这里改**，主视图不提供这两个开关。同一个平台模型在多个 Key 下出现时，它们是同一行 `abilities` 记录，只有一处能改，避免「在 Key1 里关了上架、在 Key2 里看还是开着」的困惑
- `无 Key 服务` = 所有来源都被移除或停用。标红并提示「建议下架或补充来源」
- 筛选：待上架 / 无 Key 服务 / 已上架 / 按名称搜索
- 拉取到新模型时自动建占位行（`enabled=false`），所以这个 tab 天然是「待上架清单」，运营每天只需要看这里

### 10.7 Key 卡片操作

不再有独立的「Key 管理」表格——Key 就是主视图的分组卡片。

| 操作 | 行为 |
|---|---|
| 拖拽排序 | 改变 `priority`，松手即保存；单 Key 渠道隐藏手柄 |
| 新增 Key | 主视图底部「+ 添加 Key」，弹出仅含名称 + 密钥 + 优先级的小抽屉，保存后自动拉取模型 |
| 编辑 Key | 抽屉：名称、密钥轮换（显示「已使用 3 天」）、优先级、并发上限 |
| 拉取模型 | 单卡独立拉取，失败不影响其他 Key |
| 删除 Key | 先算影响：「该 Key 服务 24 个模型，其中 3 个没有其他来源，删除后这些模型将不可用」；有独占模型时二次确认按钮变红 |
| 重置冷却 | 仅冷却中的 Key 显示，放在状态徽标旁 |

**冷却与禁用不影响卡片可见性**：冷却中整卡浅黄底，已禁用整卡灰底，仍然展开可编辑——运维需要能改一个坏掉的 Key，而不是先把它启用。

### 10.8 端点设置面板

默认折叠，标题栏显示摘要：`端点设置 · chat 默认 / messages 自定义 / gemini 默认 / responses 未启用`。

展开后每协议一行：

| 列 | 控件 |
|---|---|
| 协议 | 静态（chat / messages / gemini / responses / embeddings） |
| 模式 | Segmented：默认 / 自定义路径 / 完整 URL |
| 路径 | Input，`mode=默认` 时禁用并显示灰色占位（实际拼出的路径） |
| 鉴权 | Select：沿用渠道 / Bearer / x-api-key / x-goog-api-key |
| 测试 | 行内「测试」按钮，只测这一个端点 |

细节：

- 「默认」状态下路径框显示灰字实际值（`/v1/chat/completions`），让人知道会发生什么，而不是空白
- 改了 `messages` 端点后行尾出现「仅影响 messages 入站」的说明，避免误以为改了全渠道
- gemini + 自定义路径时校验必须含 `{model}`，不满足行内红字提示
- embeddings 行固定显示「embeddings 请求只会走此端点，不参与协议转换」，消除「默认端点是否影响它」的疑问

### 10.9 列表页与迁移辅助

| 功能 | 说明 |
|---|---|
| 新增列 | Key 数、已上架/总模型数、协议端点摘要 |
| 合并提示 | 同 `base_url` + 同 `type` 且存在 ≥2 个渠道时，列表顶部提示「检测到 N 组重复渠道，可合并为一个多渠道」，点击进入对比页 |
| 合并对比页 | 左右并排：模型并集、Key 列表、配置差异（tier/weight/并发）；确认后执行「建新渠道 → 灰度 → 停用旧的」 |
| 停用渠道标识 | 名称带「已合并-」前缀的渠道在列表中默认折叠到「已归档」分组 |

### 10.10 复用与实现建议

| 需求 | Arco 组件 |
|---|---|
| 创建向导 | `AModal` + `ASteps` + `AForm`（每步独立 `AForm`，校验通过才允许下一步） |
| Key 分组卡片 | `ACollapse`（每 Key 一个 pane）+ `ATable`（无分页、无选择列）+ 卡片头自定义插槽 |
| 平台模型映射 | `ASelect` + `allow-search` + `allow-create`，预匹配建议作为第一条 option 置顶 |
| 端点配置 | `ACollapse` + `ARadioGroup`（type=button）+ `AInput` + `ATag` |
| 卡片拖拽排序 | 原生 HTML5 draggable 或 `vue-draggable`，只在卡片头绑定，避免引入重型库 |
| 来源色点 | `ATooltip` + 行尾色点组，不新增弹窗 |

**性能约束**：单卡 50 模型 × 4 Key 也才 200 行，`ATable` 全量渲染可接受；单卡超过 100 行时组内分页（每页 50），不要做虚拟滚动（`ATable` 与折叠面板组合易出滚动跳变）。折叠状态默认只展开前 2 个 Key，避免一进页面渲染上千行。

**必须避开的项目已知坑**：
- `a-input` 没有 `feedback` 插槽，行内校验提示用 `a-form-item` 或兄弟节点 `<p>`
- `AFormItem` 必须在 `AForm layout="vertical"` 内，否则列宽参差
- 不要用视口媒体查询给固定宽度弹窗做响应式（详见项目记忆中的表达式计费弹窗案例）
- 行内编辑不要在 `ATable` 里用 `v-model` 双向绑定原数据——即时保存失败时要能回滚，用「本地副本 + 乐观更新 + 失败还原」

### 10.11 前端工作量

| 项 | 人日 |
|---|---|
| 渠道列表改造（新增列 + 合并提示） | 1 |
| 创建向导（三步 + 折叠高级，第 3 步改为拉取即同步） | 2-2.5 |
| 模型清单（Key 折叠卡 + 组内行内编辑 + 未映射置顶） | 2.5-3 |
| 平台模型映射（搜索选择器 + 预匹配建议 + 新建） | 1-1.5 |
| 模型目录（上架 / 成本 / 来源跳转） | 1.5-2 |
| 端点设置面板 | 1.5 |
| Key 卡片操作（拖拽排序 + 冷却 + 删除影响提示 + 密钥轮换） | 1-1.5 |
| 批量映射 + 空态 + 迁移对比页 | 1.5-2 |
| 合计 | **12-15** |

## 11. 性能影响评估

结论先行：**热路径（每请求）开销 ≈ 0，部分场景为净收益；新增开销集中在冷路径（catalog 重建、后台探测），可控。**

### 11.1 热路径（每请求）逐环节

| 环节 | 变化 | 量级 |
|---|---|---|
| 协议裁决 step ⓪/② | catalog 快照内一次集合查找（`native_protocols` 在加载时解析为 Go set） | 纳秒级 |
| 调度打分 / HRW / pickKey | 算法不动，仅候选集来源变化；pickKey 仍是数组序取首个可用 | 零变化 |
| 原生直连流量 | 跳过 JSON 解析重建 + 流式逐事件转换 | **CPU 净收益**——Claude Code / Gemini 原生流量越多越省，这正是旧端点设计稿的立项动机 |
| MaterializeSelection | key 级 upstream_model 从 catalog 快照内存解析 | 零额外 DB 查询（红线：禁止按请求回查 DB，§4.2） |
| Redis | 不新增任何 per-request 操作；健康/熔断键数量不变（不做 per-key 分桶） | 零变化 |
| 日志写入 | bil_usage_logs / chn_error_events +1 个 int64 列 | 可忽略；`channel_key_id` 首期不建索引 |
| 内存 | `keysByChannelModel` 嵌套 map | 5 Key × 50 模型 × 100 渠道 ≈ 2.5 万行，MB 级 |

### 11.2 冷路径与三条性能红线

| 冷路径 | 量级 | 控制措施 |
|---|---|---|
| catalog 重建 | +key_models 全表加载（万级行、数十 ms），仅在失效时发生 | **红线 1：失效防抖**——Key/KeyModels/abilities 写操作合并失效（1-2s 防抖窗口），自动采集按渠道批处理一次落库一次失效；否则批量维护 20 个 Key = 20 次全实例全量重建 + pub/sub 风暴 |
| L2 端点探测 | 每渠道每轮 ≤5 次上游请求 | `endpoint_probe_cursor` 轮转（每轮 1-2 个端点）+ 独立开关默认关 |
| 自动恢复 cron | 1 分钟一轮，partial index 扫描 | 便宜；多实例部署沿用现有 cron 领导者机制 |

**红线 2：JSONB 只解析一次**——`native_protocols` / `protocol_endpoints` 在 catalog 加载时解析为 Go 结构，请求路径禁止重复 Unmarshal。

**红线 3：不做 per-Key 并发/健康分**——渠道级租约已是 per-request Redis 操作，下沉 Key 级会让 Redis QPS 与键数量乘以 Key 数。本方案全篇未引入（Key 级只有凭证冷却一个标记），后续除非数据证明必须，不要加。

### 11.3 已知的能力限制（性能相关，文档化而非解决）

- `max_concurrency` 是渠道级租约：上游分组各自有 RPM/并发配额时，多 Key 共用一个上限，无法按 Key 限流。运营若需要分组配额隔离，只能拆渠道；未来如需支持要加 per-key 并发列（触发红线 3，需单独评估）。
- 维护性净效应取决于双轨期长短：目标态是「一条裁决链 + 配置数据」替代三处硬编码特例（multinative / 六家 / 两布尔），代码净减少；最坏情况是新旧长期并存。§4.3 第 6 条的「裁决收敛单一函数」与 §3.3.7 的「P2b 删码节点」就是为压缩双轨期设的。

## 12. 代码核查记录（2026-11-22）

### 12.1 已核实就绪（可直接复用，勿重写）

| 项 | 证据 |
|---|---|
| 调度侧多 Key：`Channel.KeyIDs` / `pickKey` / `rotateKey` / 凭证冷却按 keyID | `relaykit/dispatch/types.go:68`、`coordinator.go:447/464`、`internal/dispatchadapter/state_redis.go:37` |
| `dispatch.Outcome.KeyID` 字段已预留（探测归因只差赋值） | `relaykit/dispatch/types.go:157`、`wire.go:94-104` |
| OAuth 刷新三条路径全部按 key_id 更新，多 Key 天然安全 | `provider.go:1239`、`task/oauth_token_refresh.go:124`、`admin/channel_oauth.go:240` |
| 任务提交 / realtime 已是 Key 级取用（MaterializeSelection + d.KeyID） | `handler/relay/task.go:286`、`realtime_handler.go:213` |
| `GetChannelKeys` 已按多行返回 | `admin/channel.go:777` |
| workbench 巡检已多 Key 感知（total_keys 统计） | `admin/workbench_collectors.go:93-148` |
| 启动加密迁移全表重加密，多 Key 增量行自动覆盖 | `logic/relay/apikey.go:69-146` |
| `chn_abilities` 有 UNIQUE (channel_id, model_name)，upsert 可用 | `migrations/000001:267` |
| `chn_channel_affinities` 确为死表（仅 dao/entity 生成物与测试清表引用） | 全仓库 grep |
| 会话亲和为 Redis `dispatch:v1:bind:<sessionKey>`，绑定粒度 channel 不含 key，sessionKey 已含模型 | `relaykit/dispatch/session.go:104-105`、`coordinator.go:418-437` |
| 迁移编号 000031 空闲（当前最大 000030） | `migrations/` |

### 12.2 本次修订修正的事实错误

| 原文错误 | 修正 |
|---|---|
| state_redis.go / maintenance.go 按 relaykit/dispatch 或 admin 引用 | 均在 `internal/dispatchadapter/`；relaykit 是纯函数库（无 I/O），P3b 改熔断 Lua 实际动适配层 |
| channel_auto_test_cron.go 按 admin 引用 | 在 `internal/logic/task/` |
| MarkChannelRecovered「10 分钟爬坡窗」 | 爬坡默认 120 秒（policy.go:135）；10 分钟是 AutoDisableAfterSeconds 默认值与新渠道爬坡窗（§4.6.4） |
| chn_health_snapshots「已存 model_detail」 | 无此列，S2 拆为 S2a/S2b（§4.4） |
| 用 chn_error_events 的 relay_mode 观测协议流量 | 该表无 relay_mode 列；只能用 bil_usage_logs.relay_mode，chat 桥接流量需查 abilities（§5.3） |
| UsageRecord/AuditRecord「已有 KeyID 字段」 | 均无；仅 ChannelSelection.KeyID（provider.go:121），S3 需打通传递链（§4.5.3） |
| SupportsResponses/ChatViaResponses「渠道级」 | 渠道×模型级（chn_abilities 列，§4.5.1） |
| 「凭证耗尽升级 CHANNEL_FATAL」按熔断写入理解 | FSM 决策语义；直达渠道级熔断的是 ErrorCodeChannelNoAvailableKey 等错误码（§4.4） |
| aud_request_logs 加 channel_key_id | 该表无 channel_id，孤立 key 无法归因，本项后置不做（§4.5.3） |
| GetAdaptor 接线点「四处」 | 两套注册表共八处：channel.GetAdaptor 四处 + taskchannel.GetAdaptor 四处（§4.3） |
