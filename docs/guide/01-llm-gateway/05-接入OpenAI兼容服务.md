# 第 5 课 · 接入 OpenAI 兼容服务

[学习目录](../README.md) · [上一课](04-用Provider隔离模型服务.md) · [原讲义](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-05-openai-compatible-provider.html)

[代码讲解](#55-启动时怎样选择-provider) · [AI 开发与验收指令](#59-ai-开发与验收指令) · [整课验收](#510-整课验收)

## 5.1 前言

> 请用一句话介绍自己

[第 4 课的 Mock](04-用Provider隔离模型服务.md#42-本课目标)会复述这句话。现在想让模型真的介绍一下自己，客户端还得换接口吗？

## 5.2 本课目标

让网关支持 OpenAI 兼容服务。只要修改服务端配置并重启网关，就能在 Mock 和模型服务之间切换。**客户端始终请求 `POST /v1/chat`。**

用同一份请求试两种配置。这里多传一个可选参数 `max_output_tokens`，要求模型最多生成 128 个 Token。

```json
{
  "messages": [{"role": "user", "content": "请用一句话介绍自己"}],
  "generation": {"max_output_tokens": 128}
}
```

| `MODEL_PROVIDER` | 谁来回答 | 预期看到的 `text` |
| --- | --- | --- |
| `mock` | 网关在本机按规则回复 | Mock 回复：我收到了『请用一句话介绍自己』 |
| `openai_compatible` | 网关向模型服务发送请求 | 例如“我是一个能帮你整理笔记的 AI 助手。” |

测试时用本机临时启动的 HTTP 服务模拟模型服务，称为**假上游**。它会检查网关发来的请求，再返回固定的自我介绍。

## 5.3 验收标准

| 编号 | 操作 | 预期结果 | 怎么验证 |
| --- | --- | --- | --- |
| 01 | 启动两种模式，查 `/health` | 显示所选 Provider，未请求上游 | 查健康响应和调用次数 |
| 02 | 发送 5.2 的请求 | Mock 复述原句。兼容模式传出上限 128，取回正文、模型和用量 | 对照假上游收到的请求和客户端响应 |
| 03 | 让上游分两段回答 | 依次收到两段正文，遇到 `[DONE]` 停止 | 记录 Go 回调 |
| 04 | 发 `{}`，再模拟上游故障 | 前者返回 422，调用 0 次。后者返回 502，编号与日志一致 | 用 Gin 测试核对 |

有密钥和调用授权时，再用同一请求验证真实模型能否回答，单独记录结果。

## 5.4 技术设计

`ChatService` 通过 `ModelProvider` 发送消息。新加的**适配器**（Adapter）`OpenAICompatibleProvider` 把网关的消息转成模型服务能读懂的请求，再把回答转换回来。

```text
客户端 → POST /v1/chat → ChatService
                         ├─ Mock → 直接复述
                         └─ 适配器 → POST /v1/chat/completions → 模型服务
客户端 ← 完整的 JSON ← ChatService 补上调用编号和耗时
```

只要模型服务支持这里用到的 [Chat Completions 协议](03-从一次模型调用到模型网关的设计.md#33-chat-completions-与-responses-类-api)，就能共用这套适配器。不同服务的字段差异由它处理，聊天服务拿到的都是 `ProviderResult`。

**开发顺序**　从第 4 课的 Mock 开始，分三步接入兼容服务。

1. **读取配置**（01）。没有配置时默认选 Mock。兼容模式缺地址或密钥时，在监听端口前报错。
2. **实现适配器**（02、03）。给请求和 Provider 接口加上生成参数。先用假上游核对完整回答，再确认能逐段收到文字。
3. **接入网关**（01、04）。启动时按配置选择实现，更新健康检查、错误处理和接口说明。用同一请求复测两种模式。

## 5.5 启动时怎样选择 Provider

[main.go](../../../apps/api/main.go#L31) 的 `newHandler` 在启动时做两件事。

**先读配置。** [loadSettings](../../../apps/api/config.go#L23) 逐项取值，进程环境变量优先，其次是工作目录的 `.env`，最后用默认值。`MODEL_PROVIDER` 选实现，`MODEL_NAME` 指定兼容模式下的默认模型。

**再选实现。** [newProvider](../../../apps/api/provider_factory.go#L4) 根据配置创建对象。这样的函数叫**工厂函数**。校验只允许两种模式，所以这里检查完 Mock 就能确定另一种实现。

```go
if settings.Provider == "mock" {
    return MockProvider{}, nil
}
return NewOpenAICompatibleProvider(settings), nil
```

`newHandlerWithProvider` 把选中的对象交给 `ChatService`，把名称交给健康检查。[TestHealth](../../../apps/api/main_test.go#L22) 也要跟着更新，默认响应多了一个 `provider` 字段。

```json
{"status":"ok","provider":"mock"}
```

**看到 `openai_compatible` 就能确认密钥可用吗？** 健康检查只报告启动时的选择。验证密钥和模型名还得发一次聊天请求。

## 5.6 适配器怎样收发消息

先跟着 5.2 的数字 **128** 走一遍。

**发出去。** [ChatRequest](../../../apps/api/chat.go#L54) 把 `generation` 读成 `GenerationConfig`。[ChatService](../../../apps/api/chat_service.go#L19) 把消息、模型名和生成参数交给 `Complete`。[适配器](../../../apps/api/openai_compatible.go#L46) 的 `payload` 负责组装上游请求。

```go
return completionRequest{
    Model:       selected,
    Messages:    messages,
    Temperature: generation.Temperature,
    TopP:        generation.TopP,
    MaxTokens:   generation.MaxOutputTokens,
    Stream:      stream,
}
```

`MaxTokens` 的标签是 `json:"max_tokens"`，所以上游收到的是 `"max_tokens":128`。如果另一家服务要求 `max_completion_tokens`，就要核对这处映射。客户端仍然传 `max_output_tokens`。

创建适配器时，在 `MODEL_BASE_URL` 末尾追加 `/chat/completions`。`send` 用 `MODEL_API_KEY` 设置请求头 `Authorization: Bearer …`。取完整回答时传 `stream=false`。

<details>
<summary>展开核对生成参数的默认值和假上游收到的 JSON</summary>

| 参数 | 省略时 | 作用和范围 |
| --- | --- | --- |
| `temperature` | 0.2 | 调整随机性，范围 0～2 |
| `top_p` | 1 | 按累计概率筛选候选，大于 0 且不超过 1 |
| `max_output_tokens` | 512 | 限制输出长度，取 1～8192 的整数 |

`ChatRequest.UnmarshalJSON` 先填默认值，再解码。省略温度会保留 0.2，显式传 0 就用 0，传 `null` 则返回 422。请求可以用顶层 `model` 指定模型名，长度为 1～64 个字符。这里省略了它，适配器选用测试配置中的 `demo-a`。

```json
{
  "model": "demo-a",
  "messages": [{"role": "user", "content": "请用一句话介绍自己"}],
  "temperature": 0.2,
  "top_p": 1,
  "max_tokens": 128,
  "stream": false
}
```

</details>

**读回来。** 让假上游固定返回这份 JSON。

```json
{
  "model": "demo-a-v2",
  "choices": [{"message": {"role": "assistant", "content": "我是一个能帮你整理笔记的 AI 助手。"}}],
  "usage": {"prompt_tokens": 80, "completion_tokens": 24}
}
```

`parseCompletion` 从 `choices[0].message.content` 取出第一条回答，写入 `text`。模型名优先用响应里的 `demo-a-v2`，缺失时沿用请求的 `demo-a`。再把 `usage` 中的两项分别写入 `input_tokens` 和 `output_tokens`。缺哪项就返回 `null`，明确返回的 0 要保留。

**为什么上限是 128，返回的却是 24？** 128 是允许生成的最大长度，24 是假上游报告的输出用量。

## 5.7 怎样逐段读取回答

同一个 [适配器](../../../apps/api/openai_compatible.go#L125) 的 `Stream` 把 `stream` 改成 `true`。模型服务可以用 SSE（Server-Sent Events）在同一次 HTTP 响应中陆续发送事件。下面四个事件里，哪些应该显示给用户？

```text
data: {"choices":[{"delta":{"content":"我是一个"}}]}

data: {"choices":[]}

data: {"choices":[{"delta":{"content":"能帮你整理笔记的 AI 助手。"}}]}

data: [DONE]

```

只有第一个和第三个。`parseStreamDelta` 从 `choices[0].delta.content` 取出新增文字，`emit` 每次交出一段。空候选、角色等控制信息跳过，遇到 `[DONE]` 就停止读取。

[流式测试](../../../apps/api/openai_stream_test.go#L28) 让假上游等到第一段被接收后才发第二段。这样能证明第一段确实提前送到了。本课只在 Go 内部验证分段读取，客户端调用 `/v1/chat` 仍然一次收到全文。

## 5.8 请求失败时怎么办

- **422**　发 `{}` 时缺少 `messages`，网关直接拒绝，模型服务收不到请求。
- **502**　请求合法，但模型服务超时、连不上、返回 HTTP 错误，或返回了无法解析的回答。适配器把原因写入 `ProviderError`。

比如上游限流返回 429，[writeServiceError](../../../apps/api/chat_http.go#L49) 会向客户端返回 502。

```json
{"code":"provider_http_error","message":"模型服务返回了 HTTP 错误","run_id":"run-demo-05"}
```

凭 `run_id` 就能查到这次失败。日志只记编号和错误码，响应也不会带出密钥或上游原文。本课不自动重试或切回 Mock。

## 5.9 AI 开发与验收指令

```text
使用 $acceptance-first-dev 在 apps/api 完成第 5 课。
先读 docs/guide/01-llm-gateway/05-接入OpenAI兼容服务.md，解释切换原理，列出 01～04。
已有实现只复测和讲解。首次开发基于第 4 课的 Gin、ChatService 和 Mock，按 5.4 先写测试再实现。

按 MODEL_PROVIDER 切换 Mock 和兼容服务。提供 .env.example，Git 忽略 .env。
同步 /health、TestHealth 和 /docs。POST /v1/chat 只返回全文，不加路由、重试或降级。
用 5.2 的请求验证“请用一句话介绍自己”。Mock 复述原句，假上游收到 max_tokens=128。
按 5.6 和 5.7 检查 Complete 的正文、模型、用量和 Stream 的两段文字。验证 422 和脱敏 502。

只用临时配置、假密钥和本机 httptest，不读个人 .env，不调外部模型。
按 5.10 跑全量测试和 go vet，在隔离目录复测 Mock 并停服。指出选择实现和转换字段的代码。
按编号报告命令和结果，分清进程内测试、本机 HTTP 和未验证的真实调用。
```

## 5.10 整课验收

从项目根目录运行下面的命令，用 5.2 的同一份请求对比两种回答，无需真实密钥。

```sh
cd apps/api
go test -count=1 -v -run 'TestGateway(Mock|OpenAICompatible)/self_introduction' .
```

先比较两次输出的 `text`。Mock 复述“请用一句话介绍自己”，兼容模式返回假上游给出的自我介绍。

再看第二次输出里的 `health=0, chat=1`。查健康状态时，假上游没收到请求。发出提问后，它收到了 1 次请求。

继续在 `apps/api` 运行全量测试和静态检查。本次两项均通过。

```sh
go test -count=1 ./...
go vet ./...
```

| 编号 | 本机实测 |
| --- | --- |
| 01 通过 | [网关测试](../../../apps/api/gateway_test.go#L69) 和独立进程均选对了 Provider。健康检查访问上游 0 次，Git 已忽略 `.env` |
| 02 通过 | 本机 Mock 返回 200，复述原句，模拟用量 9 和 23。[假上游](../../../apps/api/openai_compatible_test.go#L28) 收到一次请求，上限为 128。网关返回自我介绍、`demo-a-v2` 和用量 80、24 |
| 03 通过 | 两次回调的正文拼起来与完整回答一致，`[DONE]` 之后的内容未交付。取消或回调失败后停止 |
| 04 通过 | `{}` 返回 422，未调用上游。[四类上游错误](../../../apps/api/chat_http_test.go#L153) 均返回 502，响应编号和日志一致，未泄露测试密钥 |

<details>
<summary>手动复现 · 在本机启动 Mock，发送同一句话</summary>

确认 8000 端口空闲。在项目根目录打开终端 A。

```sh
cd apps/api
MODEL_PROVIDER=mock go run .
```

在终端 B 先检查当前服务。确认本次启动成功，且 `provider` 为 `mock` 再继续。

```sh
base=http://127.0.0.1:8000
curl -i "$base/health"
```

```sh
question='{"messages":[{"role":"user","content":"请用一句话介绍自己"}],"generation":{"max_output_tokens":128}}'
curl -i "$base/v1/chat" -H 'Content-Type: application/json' -d "$question"
curl -i "$base/v1/chat" -H 'Content-Type: application/json' -d '{}'
```

第一次应返回 200，正文复述提问，模型为 `mock-1`。本项目的 Mock 按字符数模拟用量。第二次应返回 422。也可以打开[接口说明页](http://127.0.0.1:8000/docs)核对字段。回终端 A 按 Ctrl+C 停服，保留终端 B。

</details>

<details>
<summary>可选 · 保留终端 B 的请求，切换到真实模型</summary>

先完成上面的 Mock 练习。真实请求可能消耗额度。确认有授权后，在终端 A 的 `apps/api` 目录运行 `git check-ignore .env`，应输出 `.env`。仅在文件不存在时从 [`.env.example`](../../../apps/api/.env.example) 复制，用本机编辑器填写。密钥只保留在本机，不写进代码、提示词或 Git。

```text
MODEL_PROVIDER=openai_compatible
MODEL_BASE_URL=https://你的服务地址/v1
MODEL_API_KEY=你的密钥
MODEL_NAME=可用的模型名
MODEL_TIMEOUT_SECONDS=30
```

地址按服务要求填写，末尾不加 `/chat/completions`。在终端 A 重启。下面的命令只在子进程里清除可能覆盖文件的环境变量。

```sh
(
  unset MODEL_PROVIDER MODEL_BASE_URL MODEL_API_KEY MODEL_NAME MODEL_TIMEOUT_SECONDS
  go run .
)
```

终端 B 再执行 `curl -i "$base/health"`。确认 `provider` 为 `openai_compatible` 后，原样发送刚才的问题。

```sh
curl -i "$base/v1/chat" -H 'Content-Type: application/json' -d "$question"
```

应返回 200，`text` 是模型给出的回答，`model` 与所选服务相符，`run_id` 非空，`latency_ms` 非负。失败时依次检查地址中的 `/v1`、密钥、模型名、支持的字段和响应格式。结束后在终端 A 按 Ctrl+C 停服。

</details>

**真实模型**　[此前联调已通过](../../dev-log.md#2026-12-30-第-1-章第-5-课--整课验收)，当时使用了另一份输入。本次自我介绍只用 Mock 和本机假上游验证。

## 5.11 学习总结

切换服务时，工厂负责选实现，适配器负责转换请求和回答。客户端始终向 `/v1/chat` 发送同一句“请用一句话介绍自己”。

现在每个调用方还得自己写 `messages`。如果多个页面共用同一套摘要规则，改一次要找几个地方？[第 6 课](06-管理提示词模板、变量与版本.md)把共用规则写进带版本的提示词模板。
