# 第 4 课 · 用 Provider 隔离模型服务，接入 Mock

[学习目录](../README.md) · [上一课](03-从一次模型调用到模型网关的设计.md) · [原讲义](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-04-provider-abstraction-mock.html)

[代码讲解](#45-一条消息和一次请求有什么区别) · [AI 开发与验收指令](#49-ai-开发与验收指令) · [整课验收](#410-整课验收)

## 4.1 前言

[第 2 课](02-建立可测试的后端.md#整课验收)的 `/health` 已经能响应请求。[第 3 课](03-从一次模型调用到模型网关的设计.md#32-把模型调用看成一份协议)讲了怎样传递消息。现在要写聊天接口，**还没接入真实模型，怎么测试？**

先用 **Mock Provider** 在本机模拟模型服务。发“你好”就复述“你好”，改发“再见”就复述“再见”。这样无需密钥，也能判断回复是否符合预期。

## 4.2 本课目标

- 定义统一的模型调用接口 `ModelProvider`，约定怎样发送消息、取回回答。
- 实现 `MockProvider`，按固定规则复述最后一条用户消息。
- 提供 `POST /v1/chat` 接口。客户端发送“你好”，一次收到完整的模拟回复。

```json
{
  "messages": [
    {"role": "user", "content": "你好"}
  ]
}
```

预期返回 HTTP 200 和一份完整的 JSON。

```json
{
  "run_id": "run-demo-01",
  "text": "Mock 回复：我收到了『你好』",
  "model": "mock-1",
  "input_tokens": 2,
  "output_tokens": 16,
  "latency_ms": 0
}
```

“你好”有 2 个字符，整句回复有 16 个字符。Mock 用这两个数模拟输入和输出用量，不能用于计费。`run_id` 是本次调用的编号，`latency_ms` 是调用耗时，单位为毫秒。

## 4.3 验收标准

| 编号 | 操作 | 预期结果 | 验证方法 |
| --- | --- | --- | --- |
| 01 | 发送“你好” | HTTP 200，正文为“Mock 回复：我收到了『你好』” | 用 curl 核对 `text` |
| 02 | 发送 `{}` | HTTP 422，指出缺少 `messages`，Provider 调用 0 次 | 用 curl 看错误，在 Gin 测试中计数 |
| 03 | 连续发送两次“你好” | 六个字段齐全，正文相同，模型为 `mock-1`，用量为 2 和 16，编号不同，耗时非负 | 对照两次响应 |
| 04 | 不配置模型密钥，用 Mock 启动 | `/health` 和 `/docs` 可访问，聊天成功 | 本机启动并请求三个接口 |

## 4.4 技术设计

如果把“我收到了”直接写进 Gin 路由，换模型就要改路由。我们用 `ModelProvider` 接口约定怎样发送消息、取回回答。聊天服务只调用这个接口，今天由 `MockProvider` 负责回复，下一课就能换成真实模型服务。

```text
客户端发送“你好”
  → Gin 读取并校验请求
  → ChatService 调用 Provider 的 Complete 方法
  → MockProvider 找到“你好”，拼出固定格式的回复
  ← ChatService 补上 run_id 和 latency_ms
  ← Gin 返回 HTTP 200 和完整的 JSON
```

### 任务拆解

从第 2 课的 Gin 服务开始。整课做一个聊天接口，按以下顺序实现，每一步都能单独检查。

| 步骤 | 要做什么 | 怎么知道做对了 |
| --- | --- | --- |
| 1 | 定义聊天数据结构和校验规则 | 能读出“你好”，拦住 `{}`（01、02） |
| 2 | 定义 `ModelProvider` 接口 | 测试用的实现能返回全文，也能按顺序交付片段（01） |
| 3 | 实现 `MockProvider` | 无需密钥，片段拼接后与完整回复一致（01、04） |
| 4 | 把 Mock 传给 `ChatService` | 同样的请求得到相同正文和不同编号（03） |
| 5 | 在 Gin 注册聊天路由，更新 `/docs` | 按 01～04 检查本机服务 |

## 4.5 一条消息和一次请求有什么区别？

下面的代码节选自第 4 课（`606c86f`）。源码链接指向当前项目，[第 5 课](05-接入OpenAI兼容服务.md#56-适配器怎样收发消息)给请求和 Provider 方法增加了生成参数。

在 [chat.go](../../../apps/api/chat.go) 里，“你好”是一条 `ChatMessage`。发起一次请求时，`ChatRequest` 可以带一条消息，也可以带整段对话。

```go
type ChatMessage struct {
    Role    string `json:"role"`
    Content string `json:"content"`
}

// ChatRequest 按对话顺序携带消息。Model 为 nil 时由服务选择模型。
type ChatRequest struct {
    Messages []ChatMessage `json:"messages"`
    Model    *string       `json:"model,omitempty"`
}
```

`[]ChatMessage` 按顺序保留消息。省略 `model` 或传 `null` 时，`Model` 为 `nil`，Mock 默认使用 `mock-1`。指定模型名时，Mock 会把这个名字原样返回。

回复也分两层。Provider 交回 `ProviderResult`，其中有正文、实际模型和用量。网关再补上调用编号和耗时，组成发给客户端的 `ChatResponse`。这样，换一个模型服务也能沿用同一套计时和编号规则。

用量字段用 `*int` 表示。`nil` 会写成 JSON 的 `null`，表示用量未知。已知消耗为零时写 `0`。

## 4.6 Provider 怎样生成回答？

[provider.go](../../../apps/api/provider.go) 里的 `ModelProvider` 只规定调用方式。具体回复由实现它的类型生成。

```go
type ModelProvider interface {
    Complete(ctx context.Context, messages []ChatMessage, model *string) (ProviderResult, error)
    Stream(ctx context.Context, messages []ChatMessage, model *string, emit func(string) error) error
}
```

两个方法都接收请求上下文 `ctx`、有序消息和可选模型名。`ctx` 用来传递取消和超时信号。

- `Complete` 一次返回完整结果和错误。只有错误为 `nil` 时才读取结果。
- `Stream` 每次调用 `emit` 交出一段新增文字。正常结束返回 `nil`，取消或回调报错时停止并返回错误。

Go 的接口由类型隐式实现。只要方法名和签名都符合，`MockProvider` 就可以用在需要 `ModelProvider` 的地方。少一个方法，编译就过不了。

### 为什么从后往前找？

看 [MockProvider.Complete](../../../apps/api/mock_provider.go)。用户先说“你好”，再说“再见”，后面还有一条助手消息“好的”。直接取最后一条会拿到“好的”。

```go
var lastUserMessage string
for i := len(messages) - 1; i >= 0; i-- {
    if messages[i].Role == RoleUser {
        lastUserMessage = messages[i].Content
        break
    }
}
```

循环先跳过助手的“好的”，找到用户的“再见”就用 `break` 停下。如果没有用户消息，引号里就留空。

模拟输入用量只数“再见”这两个字。Go 的 `len("再见")` 得到的是 6 个字节，用 `utf8.RuneCountInString("再见")` 数 Unicode 码点才能得到 2。

### 流式输出一定要用异步吗？

流式关注用户能否分段收到文字。异步关注程序等待时能否让出执行机会。即使异步等待，如果最后才一次返回全文，用户也看不到中间的文字。

Mock 的 `Stream` 先调用 `Complete`，再每隔 30 毫秒把一个字符交给 `emit`。这里用同步回调就能分段交付。代价是 `emit` 处理得慢，下一个字符也要等。若回调本身会阻塞，它也需要检查 `ctx` 的取消信号。

本课只在 Go 测试里验证分段和取消。`POST /v1/chat` 调用的是 `Complete`。

## 4.7 为什么把 Provider 传给聊天服务？

在 [main.go](../../../apps/api/main.go) 注册路由时，把选好的 Provider 交给聊天服务。这叫**依赖注入**。

```go
router.POST(chatPath, chatHandler(NewChatService(provider)))
```

传入 Mock 就能复述“你好”。换一个实现，[ChatService.Chat](../../../apps/api/chat_service.go) 仍然只调用一次 `Complete`。

```go
started := time.Now()
result, err := s.provider.Complete(ctx, req.Messages, req.Model)
latencyMS := time.Since(started).Milliseconds()
if err != nil {
    return ChatResponse{}, err
}
```

`latency_ms` 只计算这次 `Complete` 的耗时，不足一毫秒记为 0。失败时返回空响应和原错误。成功时生成新的 `run_id`，即便两次都发“你好”，也能区分两次调用。后续的日志、调用追踪和任务回放都可以用它定位记录。

## 4.8 为什么发空对象会收到 422？

[main.go](../../../apps/api/main.go) 把 `POST /v1/chat` 交给 [chatHandler](../../../apps/api/chat_http.go)。`{}` 是合法 JSON，能解码成 `ChatRequest`，但里面一条消息也没有。解码后还要调用 `Validate`。

```go
if err := req.Validate(); err != nil {
    c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
    return
}

resp, err := service.Chat(c.Request.Context(), req)
```

消息列表至少有一条，角色只能是 `system`、`user` 或 `assistant`，正文不能为空串。校验失败时，处理函数写回 422 后立即返回，`service.Chat` 不会执行。

如果请求合法，调用却失败了，第 4 课返回通用 500。[第 5 课](05-接入OpenAI兼容服务.md#58-请求失败时怎么办)会用 `ProviderError` 区分上游故障，对外返回 502 和脱敏后的错误码、说明与编号。

## 4.9 AI 开发与验收指令

把下面整段交给 AI，一次完成开发和验收。

```text
使用 $acceptance-first-dev 在 apps/api 完成第 4 课。读 docs/guide/01-llm-gateway/04-用Provider隔离模型服务.md。
先解释 Provider 的作用，列出 01～04 的验收标准。已有实现只复测，保留后续课功能。
首次开发从第 2 课的 Go 和 Gin 服务开始，按 4.4 的五步先写测试、确认失败后再实现。

实现 POST /v1/chat，保留 /health，更新 /docs。角色限 system、user、assistant，正文非空，保留顺序和空白。
把 MockProvider 传给 ChatService。Complete 返回全文、模型和用量。Stream 每 30 毫秒回调一个字符，
拼接应与全文相同，取消或回调失败就停止。只在 Go 测试中验证 Stream。HTTP 只返回全文，不接外部模型。

01 发送 {"messages":[{"role":"user","content":"你好"}]}，预期 200 和“Mock 回复：我收到了『你好』”。
   测试里把“你好”和“再见”放在同一请求中，应只复述“再见”。
02 发送 {}，预期 422，指出 messages。用 Gin 测试确认 Provider 调用 0 次。
03 连发两次“你好”，核对 text、model=mock-1、input_tokens=2、output_tokens=16，
   run_id 非空且不同，latency_ms 非负。
04 运行 go test -count=1 ./... 和 go vet ./...。按 4.10 用 MODEL_PROVIDER=mock 启动，无需密钥。
   先查 /health，确认是本次启动的 Mock 后用 curl 复测 01～03，检查 /docs，停止本次服务。

按编号报告命令和实测结果，区分进程内测试与本机 HTTP。指出选取最后一条用户消息和拦截空请求的代码位置。
```

## 4.10 整课验收

### 在本机发送“你好”

确认 8000 端口空闲。在项目根目录打开终端 A，指定本次使用 Mock。

```sh
cd apps/api
MODEL_PROVIDER=mock go run .
```

在终端 B 先检查服务，并打开[接口说明页](http://127.0.0.1:8000/docs)查看 `POST /v1/chat`。

```sh
curl -i http://127.0.0.1:8000/health
```

当前项目应返回 `{"status":"ok","provider":"mock"}`。第 4 课版本固定使用 Mock，只返回 `{"status":"ok"}`。如果服务没启动成功或无法确认使用 Mock，先别发消息。

把下面的命令执行两次，对照 [4.2 的响应](#42-本课目标)检查正文和编号。

```sh
curl -i http://127.0.0.1:8000/v1/chat \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"你好"}]}'
```

再发一个缺少 `messages` 的请求，预期返回 422。

```sh
curl -i http://127.0.0.1:8000/v1/chat \
  -H 'Content-Type: application/json' -d '{}'
```

回到终端 A，按 Ctrl+C 停止本次服务。

### 用自动化测试检查调用次数

在 `apps/api` 运行。

```sh
go test -count=1 -v -run '^TestChatHTTP(Mock|InvalidRequest)$' .
go test -count=1 ./...
go vet ./...
```

[TestChatHTTPMock](../../../apps/api/chat_http_test.go) 在同一次请求里发送“你好”和“再见”，检查回复是否只复述“再见”。`TestChatHTTPInvalidRequest` 用计数器确认无效请求没有调用 Provider。

<details>
<summary>展开查看数据校验、流式输出和计时的专项测试</summary>

```sh
go test -count=1 -v -run '^Test(ChatRequest|ChatResponse|ModelProvider|MockProvider|ChatService)' .
```

| 测试 | 实测结果 |
| --- | --- |
| [数据协议](../../../apps/api/chat_test.go) | 空字符串无效，空格和换行原样保留。未知用量与 0 分别返回 `null` 和 `0` |
| [Provider 接口](../../../apps/api/provider_test.go) | 测试实现依次交付两段文字，拼接后与完整回答一致 |
| [Mock](../../../apps/api/mock_provider_test.go) | 虚拟时钟测得每个字符间隔 30 毫秒。提前取消没有输出，首字符后取消或回调失败只收到一个字符 |
| [聊天服务](../../../apps/api/chat_service_test.go) | 换用测试实现，模拟等待 37 毫秒，记录也是 37 毫秒。失败时没有把部分回答交给客户端 |

</details>

### 实测结果

第 4 课版本（`606c86f`）和当前项目（`cea5e46`）分别在没有 `.env` 和模型密钥的目录中复测。全量测试和 `go vet` 均通过。

| 编号 | 结果 | 验证到哪一步 |
| --- | --- | --- |
| 01 | 通过 | 本机 HTTP 返回 200，正文为“Mock 回复：我收到了『你好』”。进程内测试传入两条消息，只复述“再见” |
| 02 | 通过 | 本机发送 `{}` 返回 422，错误指出 `messages`。进程内计数为 0 |
| 03 | 通过 | 两次“你好”均返回六个字段，模型 `mock-1`，用量 2 和 16，编号不同，耗时非负 |
| 04 | 通过 | 无密钥启动成功，`/health` 和 `/docs` 均返回 200，聊天可用 |

## 4.11 学习总结

发“你好”能收到固定回复，发 `{}` 会在调用模型前被拦下。把回复规则放在 Provider 里，换模型时就可以保留同一个聊天接口。

[第 5 课](05-接入OpenAI兼容服务.md)用“请用一句话介绍自己”比较 Mock 和真实模型的回复。
