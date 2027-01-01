# 第 8 课 · 处理输出失败与 Schema 变更

[学习目录](../README.md) · [上一课](07-定义结构化输出契约.md) · [原讲义](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-08-structured-output-recovery.html) · [第 9 课原讲义](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-09-reliability-routing.html)

**讲义已准备，实践未验证。** 第 7 课的[独立解析函数](07-定义结构化输出契约.md#字段与解析验收)和[摘要接口](07-定义结构化输出契约.md#接口验收)已通过本机验收。当前模型只答一次，校验失败就返回 502。

AI 开发与验收指令　[1 处理摘要失败](#ai-指令-1-处理摘要失败) · [2 管理版本与回归样本](#ai-指令-2-管理版本与回归样本)

## 8.1 前言

模型已经答完了。第一次，它交来这样的摘要。

```json
{"title": "示例", "keywords": "not-an-array"}
```

看出两个问题了吗？它漏了 `summary`，还把 `keywords` 写成了字符串。第 7 课的 `ParseSummary` 会拒绝这段 JSON。假如允许模型改一次，第二次它交来下面的结果。

```json
{"title": "示例", "summary": "...", "keywords": ["gateway"]}
```

第二份能通过结构校验。只看最后这份，能看出模型调用了几次、两次一共花了多少吗？如果第二份还是错的，又该告诉调用方什么？

### 本课目标

用两份答复练习**有限纠错**。只要求修正结构，再从头校验，仍不合格就明确失败。两次用量都要算。最后检查换版后旧客户端能否读取结果。`"..."` 只用于练习字段校验。

### 验收标准

| 编号 | 操作 | 预期与验证方法 |
| --- | --- | --- |
| A | 单独解析开头两份文本 | 第一份报结构错误且不泄露字段值，第二份通过。用固定样本比对错误码和结果 |
| B | 让测试替身先错后对、连续出错、用完预算 | 记录调用和重新校验的结果，最多两次。检查总耗时、用量、费用上限和失败响应 |
| C | 重放旧结果，换成不兼容组合 | 旧版可读，错误搭配在调用前被拒绝。逐行运行九类回归样本并核对调用次数 |

**技术设计**　解析函数只看一份文本。服务层知道还剩多少时间和费用，决定能否再调用。接口负责告诉客户端最终状态。版本检查放在发请求之前，以免花钱生成一份调用方读不了的结果。

## 8.2 为失败建立稳定分类

同样是没拿到摘要，下一步取决于原因。用固定错误码做判断，避免程序依赖报错文案。

| 错误码 | 判断依据 | 处理 |
| --- | --- | --- |
| `empty_output` | 成功返回的文本为空或全是空白 | 预算允许时纠错 |
| `invalid_json` | 语法不合法，例如夹了 Markdown 围栏 | 提醒只返回 JSON |
| `schema_validation_failed` | JSON 合法，字段缺失、类型或约束有误 | 给出安全的字段提示 |
| `output_truncated` | 上游明确报告达到输出上限 | 停止本轮，调整预算后另发请求 |
| `content_rejected` | 上游明确报告内容拒绝 | 明确返回，不自动绕过 |
| `repair_exhausted` | 可纠错的结果仍不合格，已无纠错预算 | 进入约定的失败或降级流程 |

[ProviderResult](../../../apps/api/chat.go#L133) 只有文本、模型和两项用量。[parseCompletion](../../../apps/api/openai_compatible.go#L165) 没有传出停止原因或拒绝标记。仅凭半截 `{"title":` 只能判为 `invalid_json`。练习时把截断或拒绝信号单独传给判断函数，不改 Provider 接口。超时、429 和 5xx 留给第 9 课。

## 8.3 把解析与调用分开

**错误分类（A）**　从 [ParseSummary](../../../apps/api/structured.go#L20) 开始。它是纯函数，相同文本给出相同判断，无须启动网关。保留签名和原有错误说明，给 `StructuredOutputError` 增加 `Code` 和 `Details`。下面几行示例放在已有的 `err != nil` 分支里，`raw` 是原来的 `jsontext.Value`。

```go
code := "schema_validation_failed"
switch {
case strings.TrimSpace(rawText) == "":
    code = "empty_output"
case !raw.IsValid():
    code = "invalid_json"
}
```

先查空白，否则空文本会落到语法错误。用现有解析器试第一份答复，`encoding/json/v2` 先报 `/keywords` 类型错误。用 `errors.As` 取出 `*json.SemanticError`，就能把这个已知路径映射成下面的安全详情。

```json
{"code":"schema_validation_failed","details":[{"loc":["keywords"],"type":"type_mismatch"}]}
```

`loc` 只放已知字段，`type` 表示错误类别。陌生字段名也可能含隐私，拿不准就留空。响应、日志和纠错提示都不带字段值、原始错误或整份回答。

把第一份的 `keywords` 改成 `["gateway"]`，仍然缺少 `summary`。所以，修正一个字段后还要重新校验整份结果。

## 8.4 实现有限纠错

**有限纠错（B）**　先完成 A 和[第 7 课的接口验收](07-定义结构化输出契约.md#接口验收)。`Summarize` 默认最多纠错一次。把 `run_id` 提到首次调用前生成，两次尝试共用一个编号。

**先走一遍成功路径。** 用“模型调用完成，但结构不符合业务契约。”作原文，让[测试替身](../../../apps/api/chat_service_test.go#L14)按 8.1 的顺序回答，模拟输入和输出用量分别为 100/30、120/40，预期只纠错一次，返回 `gateway`，合计 220/70。

每轮沿用 [ModelProvider](../../../apps/api/provider.go) 的四个参数。`ctx` 带整个任务的截止时间，`messages` 是本轮消息。低随机性有助于稳定格式。

```go
generation := GenerationConfig{Temperature: 0, TopP: 1, MaxOutputTokens: 512}
reply, callErr := s.provider.Complete(ctx, messages, nil, generation)
```

1. **查预算。** 两次调用共用截止时间。剩余时间、Token 或费用不足以安排下一次调用时就停止。关闭纠错时只调一次。
2. **先记账再校验。** `callErr != nil` 时返回调用错误。否则记下用量，先排除明确的拒绝和截断，再调用 `ParseSummary(reply.Text)`。通过就返回。
3. **只修结构。** 仅 8.2 前三类错误可以再试。新建消息，只带可重发的必要材料、字段约束和脱敏错误。不改原消息，不重发完整系统提示、密钥、隐藏上下文或日志。没有安全材料就停止。
4. **再验一次。** 第二份也要完整校验。仍不合格就停止，保留末次原因。首次成功记 `retry_count=0`，发起纠错后记 1。

这是一段发给**摘要模型**的纠错提示示例，实际请求还需带上获准重用的材料。

```text
保持原摘要任务和事实。上一次 keywords 类型有误。
只返回 summary.v1 的 JSON 对象。title 和 summary 是非空字符串，
keywords 是含 1～5 个非空字符串的数组。不要加其他字段、解释或 Markdown 围栏。
```

**算一次预算。** 假设总限时 2 秒，每次最多输入 128、输出 512，先留 640 Token。两次上限 1280 Token，按每个 1 单位计费，费用上限也设为 1280。若只给 640，首轮花掉 130 后剩 510，第二次就不能发。

这是演练数据。实际接入要按模型核算输入上界和单价，不能用字符数代替。预留和实耗分开记，任一次缺少某项用量，该项合计为 `null`，不能把未知部分的预留当作可用余额。

## 8.5 纠错耗尽后返回什么

把第二次答复也换成第一份。两次都失败，内部状态是 `repair_exhausted`。实时摘要选择明确失败（`failed`），返回 HTTP 502，标明本次请求和校验用的 Schema，不带 `result`。

```json
{
  "error": {
    "code": "structured_output_repair_exhausted",
    "message": "模型输出未通过业务 Schema 校验",
    "retryable": false,
    "run_id": "run_123",
    "schema": {"id": "summary_result", "version": "1.0.0"}
  }
}
```

`retryable=false` 表示客户端不要原样重试，用户修改输入后可创建新任务。这里约定 `summary_result@1.0.0` 对应成功响应的 `summary.v1`。耗尽时客户端要读 `error.code`。关闭纠错时保留第 7 课的 502 和顶层 `code=invalid_structured_output`。

其他恢复方式由业务决定。缓存键至少包含输入哈希、模型路由、提示词和 Schema 版本，只复用验过的结果，标明 `source=cache`、`degraded=true` 和数据时间。转人工返回 202 和 `review_id`。降级为文本要换响应类型，减少字段要换成调用方接受的 Schema。不能静默换成 Mock。

### AI 指令 1 处理摘要失败

```text
使用 $acceptance-first-dev，读 docs/guide/01-llm-gateway/08-处理输出失败与Schema变更.md 的 8.1～8.5。
在 apps/api 先列 A、B 的验收标准，只用本机测试替身。已有实现先复测。已通过的步骤只讲解，不改代码或进度。

A 先写并运行 TestSummaryClassification，再给 StructuredOutputError 增加错误码和安全详情。
  保持 ParseSummary 的签名、错误说明和失败零值。空白报 empty_output，围栏 JSON 报 invalid_json。
  8.1 第一份报 schema_validation_failed，只透露 keywords 和问题类型，不含原值。第二份通过。

若第 7 课摘要接口尚未通过验收，只做并验收 A，标明 B 未验证，不补做接口。
B 先写并运行 TestSummaryRepair，再给 Summarize 加一次有限纠错。按 8.4 先错后对，
  复用 run_id，核对请求脱敏、完整复验、关键词 gateway、合计用量 220/70 和未知用量。
  连错两次按 8.5 返回 502。关闭纠错保留原协议。预算不足、明确拒绝、截断或调用故障都不再发。
不改聊天接口，不接外网。按“分类与纠错验收”报告命令、每轮分类、调用次数、耗时、用量和未测项。
```

### 分类与纠错验收

在 `apps/api` 分别运行已实现部分的测试，确认新用例确实执行。

**A 未验证。** 第 7 课的解析器已能拒绝第一份、从第二份读到 `gateway`。新增分类后，还要核对错误码与脱敏详情。只修正关键词时，仍应报结构错误。

```sh
go test -count=1 -v -run '^(TestSummaryClassification|TestParseSummary.*)$' .
```

**B 未验证。** 用 `httptest` 检查响应，测试替身核对次数。实现纠错后，第 7 课的[单次失败用例](../../../apps/api/summary_http_test.go#L94)要显式关闭纠错。

```sh
go test -count=1 -v -run '^(TestSummaryRepair|TestSummaryHTTP|TestChatHTTP)' .
```

首次成功只调一次。先错后对时，关键词为 `gateway`，合计用量为 220/70。连续失败两次返回 8.5 的 502。让第一次耗尽时间，或分别把 Token、费用上限调到 640，预期没有第二次调用。明确拒绝、截断、上游超时也都不纠错。

## 8.6 管理 Schema 演进

**版本与回归（C）**　接着 B，把第二份结果保存为旧样本。[`summary.v1`](../../../apps/api/summary.go#L3) 标识响应结构，`summary.basic@1.0.0` 标识生成它的提示词。只改提示词措辞时，Schema 可以保持原版。

从这份旧样本出发，试着判断三种改动。

- **Patch · 1.0.1**　只改字段描述，旧结果仍能读。
- **Minor · 1.1.0**　新增可选或有默认值的字段时，还得看旧客户端能否读。实测给第二份加 `"language":"zh"`，旧 `ParseSummary` 就会拒绝。对旧客户端仍要输出原来三个字段。
- **Major · 2.0.0**　删除或改名、把关键词改成字符串、增加必填字段或收紧约束使旧数据失效，都需要新主版本。比如至少两个关键词会淘汰只有 `gateway` 的旧结果。

在 [PromptRegistry](../../../apps/api/prompts.go#L125) 旁显式登记可用组合。下例只展示配对检查，`prompt` 是刚渲染的 `RenderedPrompt`，`schemaVersion` 是选中的精确版本。在 `Complete` 前拒绝不匹配的组合，不能自动换版。

```go
allowed := map[[3]string]bool{
    {"summary.basic", "1.0.0", "1.0.0"}: true,
}
compatible := allowed[[3]string{prompt.PromptID, prompt.Version, schemaVersion}]
```

这里只处理 `summary_result` 一种结构。每次调用分别保留 `schema_id`、`schema_version`、`prompt_id`、`prompt_version`、`logical_model` 和 `provider_model`。后两项区分业务选的逻辑模型和实际回答的模型。当前没有逻辑路由，未知就留空。先在演练记录中核对，第 10 课再接调用记录。

发布时先让新旧样本分别走两版校验，再迁移调用方、停止旧版新写入、保留历史读取。必要时在网关显式把 v2 转成 v1，再按 v1 校验，保留原始记录。

## 8.7 建立失败样本回归集

把下面九类输入和预期存进 `apps/api` 的表驱动测试。前六类不调用模型。第 13 课再把样本用于基准任务（Golden Tasks）和受控故障演练。

| 编号 | 怎样构造 | 预期 |
| --- | --- | --- |
| 1 | 直接用第二份 | 成功，关键词为 `gateway` |
| 2 | 在第二份前后加 Markdown 代码围栏 | `invalid_json`，不偷偷去掉围栏 |
| 3 | 从第二份删去 `summary` | `schema_validation_failed` |
| 4 | 只把 `keywords` 换成字符串 | `schema_validation_failed` |
| 5 | 多出 `"debug":true` | `schema_validation_failed` |
| 6 | 截断第二份，在结束前删去右花括号 | 仅有文本报 `invalid_json`，另给明确的上限信号才报 `output_truncated` |
| 7 | 第一份 → 第二份 | 调用 2 次，纠错 1 次后成功 |
| 8 | 第一份 → 第一份 | 调用 2 次，进入 `repair_exhausted` |
| 9 | 旧样本对照 v1 和要求两个关键词的新版规则 | v1 接受，新规则拒绝。旧模板错配新版时模型调用 0 次 |

## 8.8 故障演练

用[测试替身](../../../apps/api/chat_service_test.go#L14)重放 8.4 的请求。它先增加 `calls` 再执行回调，所以用 `replies[p.calls-1]` 就能依次取出两份答复。

<details>
<summary>在同包 Go 测试中准备两份答复和模拟用量</summary>

在测试文件导入 `context`，把示例放在测试函数里。

```go
replies := []ProviderResult{
    {Text: `{"title": "示例", "keywords": "not-an-array"}`,
        Model: "mock-1", InputTokens: new(100), OutputTokens: new(30)},
    {Text: `{"title": "示例", "summary": "...", "keywords": ["gateway"]}`,
        Model: "mock-1", InputTokens: new(120), OutputTokens: new(40)},
}
p := &recordingChatProvider{}
p.complete = func(ctx context.Context, msgs []ChatMessage, _ *string, _ GenerationConfig) (ProviderResult, error) {
    if p.calls > len(replies) {
        t.Fatal("超出调用预算")
    }
    return replies[p.calls-1], nil
}
```

用 8.4 的原文调用一次 `NewChatService(p).Summarize`。要检查两轮消息，在回调内分别保存 `msgs` 的副本，替身的 `messages` 只保留最近一轮。

</details>

**重放两次。** 先确认成功时总费用为 290 个单位。再把第一轮输入用量改为 `nil`，预留足够时仍可成功，合计应为 `null/70`，总费用未知。

### AI 指令 2 管理版本与回归样本

```text
使用 $acceptance-first-dev，读 docs/guide/01-llm-gateway/08-处理输出失败与Schema变更.md 的 8.6～8.8。
在 apps/api 确认 A、B 已通过，只做 C。已有实现先复测，通过后只讲解，不改文件或进度。
先列验收，写并运行 TestSummaryCompatibility 和 TestSummaryRecoveryCases，再实现调用前的版本检查。
按 8.7 固定九类回归样本。旧版接受第二份，新版要求两个关键词时拒绝它。旧模板错配新版时零调用。
核对六项版本与模型信息。重放 8.8，检查两次调用、一次纠错、220/70、未知时 null/70 和耗尽时 502。
只用本机测试替身，不改旧样本和对外协议，不做路由或持久化。按 8.9 报告命令、实测、未测项和拒绝错配的位置。
```

## 8.9 本课验收

**A、B、C 均未验证。** 实现后在 `apps/api` 运行，确认四个新测试和九类子用例都出现。没有匹配用例的 `PASS` 不算通过。

```sh
go test -count=1 -v -run '^TestSummary(Classification|Repair|Compatibility|RecoveryCases)$' .
go test -count=1 ./...
```

用开头两份答复做最后一次演练，逐项对照。

1. **A**　不用 Provider 也能单独解析两份文本。
2. **A、B**　错误码稳定，详情、日志、响应和纠错消息不暴露原值。
3. **B**　最多纠错一次，时间、Token 和费用任一不足都会停止。
4. **B**　第二份必须重新校验，只修正关键词仍失败。两次尝试都计入总耗时与用量。
5. **B**　耗尽后明确失败，无成功结果。缓存、人工和文本降级只作方案比较。
6. **C**　能按 ID 和版本识别旧结果，不兼容组合在调用前被拒绝。
7. **C**　至少九类样本可重复运行，包括失败后成功和最终失败两条路径。

## 8.10 学习总结

一次任务可以有两次调用，两次都要记账。当前已验证第 7 课的单次调用和校验失败响应，分类、纠错和版本回归仍待实践。[第 9 课](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-09-reliability-routing.html)再处理超时、限流、退避、备用模型和路由，两层要共享总预算。
