# 第 4 课 · 用 Provider 隔离模型服务，接入 Mock

[学习目录](../README.md) · [上一课](03-从一次模型调用到模型网关的设计.md) · [原讲义](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-04-provider-abstraction-mock.html)

**已完成。** 任务 1～5 均已通过。可以从[任务 5 的路由测试](#49-任务-5--让-gin-接收-post-v1chat)查看怎样确认无效请求没有调用 Provider，或按[整课验收](#410-整课验收)在本机复现无密钥聊天。

## 4.1 需求背景

第 2 课的 `GET /health` 总能返回同一句话。第 3 课里，用户先要求概括订单公告，又追问订单导出是否受影响。假如后端错把第一句当成当前问题，健康检查依然能通过。怎样才能看出后端究竟把哪句话交给了模型？

本课先用一个本地程序模拟模型，叫作 `MockProvider`。它会按固定格式复述**最后一条用户消息**。看它复述的是公告还是追问，就知道它选了哪一句。要判断订单导出是否真的受影响，仍然要查代码或依赖清单。

## 4.2 功能需求

沿用[第 3 课 3.9](03-从一次模型调用到模型网关的设计.md#39-从技术设计到开发任务)的对话。完成本课后，调用方应能在没有模型密钥的情况下，把下面的 JSON 发给本机的 `POST /v1/chat`。

```json
{
  "messages": [
    {"role": "system", "content": "只依据原文作答，缺少的信息请明确说明。"},
    {"role": "user", "content": "订单接口将在下月移除 buyer_name 字段。请用一句话概括变更，并说明影响哪些调用方。"},
    {"role": "assistant", "content": "订单接口下月将移除 buyer_name 字段，公告未列出受影响的调用方。"},
    {"role": "user", "content": "那订单导出会受影响吗？"}
  ]
}
```

**成功时预期收到 HTTP 200。** 下面是目标响应的例子。`run_id` 和 `latency_ms` 由服务在每次调用时产生，验收时不用逐字匹配这两个值。

```json
{
  "run_id": "run-demo-01",
  "text": "Mock 回复：我收到了『那订单导出会受影响吗？』",
  "model": "mock-1",
  "input_tokens": 11,
  "output_tokens": 25,
  "latency_ms": 0
}
```

这里的 11 和 25 分别是最后一句用户消息和整句 Mock 回复的字符数，只用来模拟用量，不代表真实 Token 数。如果提交 `{}`，应收到 HTTP 422，提示缺少 `messages`，并且不调用模型。原有 `/health` 和 `/docs` 要继续可用。

本课的 HTTP 接口只返回完整结果。逐段接收和取消先在 Go 进程内验证。第 5 课再接厂商、传生成参数，第 11 课再让浏览器接收和停止流式输出。

**边界用例。** 任务 1、2 的测试缩短了前文，还把最后一句改成 `" 那订单导出会受影响吗？\n"`。开头有空格，末尾有换行，用来检查原文有没有被改动。任务 3 同时测试两个版本。

## 4.3 验收标准

| 编号 | 前置条件与操作 | 可观察的预期结果 | 验证方法 |
| --- | --- | --- | --- |
| 1 | 解码带空格和换行的对话，再试 `model` 为 `null` 和 `"demo-a"` | 三种角色、顺序、原文保持不变。模型名省略或为 `null` 时是 `nil`，指定时保留原值 | 对照解码及校验后的 Go 字段 |
| 2 | 传入缺失、为 `null` 或空的消息列表，或把某条消息的角色、正文改错 | 拒绝请求并指出字段和适用的消息下标。正文至少一个字符，单个空格符合讲义要求 | 用合法边界和 8 组错误输入检查 `Validate()` |
| 3 | 构造内部结果，给对外响应补上编号和耗时，编码为 JSON | 响应有六个约定字段。输入和输出用量分别保留未知、零和正整数 | 对照 JSON 的键和值，检查 `null` 字段没有消失 |
| 4 | 在同一 Go 模块运行原有测试 | 健康检查、文档和路由行为保持通过 | 运行整个模块的测试 |
| 5 | 把测试实现赋给 `ModelProvider`，用带空格和换行的对话调用 `Complete` | 编译通过，一次取得完整的 `ProviderResult` | 检查文本、实际模型名和可空用量 |
| 6 | 用同一组消息调用 `Stream` | 按序收到两段新增文本，拼接后与给定的完整回答一致，正常返回 `nil` | 记录并比较每次回调的内容及最终结果 |
| 7 | 在调用前取消、收到第一段时取消，或让第一次回调报错 | 已取消时两种方法都返回取消错误，流没有输出。中途取消或报错后没有第二段 | 用 `errors.Is` 检查错误并核对回调次数 |
| 8 | 加入接口后重跑整个模块 | 原有聊天数据、校验和路由测试保持通过 | 运行全量测试 |
| 9 | 依次传入用户的“你好”“再见”和助手的“好的”，重复调用两次 | 两次都得到“Mock 回复：我收到了『再见』” | 比对精确文本，再用订单追问验证空格和换行 |
| 10 | 省略模型名、传空串或指定名称，另试仅有系统消息的对话 | 默认 `mock-1`，指定名称则保留。没有用户消息时引号内为空 | 核对模型名和按字符模拟的两项用量 |
| 11 | 对相同输入调用 Mock 的 `Stream`，含中文和表情 | 每隔 30 毫秒交付一个 Unicode 码点，拼接后与普通调用一致 | 用虚拟时钟检查间隔，验证每段和全文 |
| 12 | 预先取消、等待首字符时超时、首字符后取消或回调失败 | 立即返回对应错误，没有后续字符 | 检查错误、回调次数和虚拟耗时 |
| 13 | 禁用网络并清空测试进程环境运行 Mock 专项，再运行模块回归 | 无需密钥即可通过，旧行为保持不变 | macOS 禁网沙箱、全量测试及静态检查 |
| 14 | 对 4.2 的请求调用两次聊天服务 | 每次只调用一次 `Complete`，正文、实际模型名、用量与示例一致。两次编号非空且不同，耗时非负 | 用 Mock 和记录调用次数的测试实现核对 |
| 15 | 换成测试实现，指定模型名，让它返回一项未知用量和一项零用量 | 收到的上下文、消息顺序和模型名正确，换实现后回复随之改变，用量分别保留为 `null`、`0` | 检查入参并把响应编码为 JSON |
| 16 | 让测试实现返回错误 | 调用方能收到错误，服务没有把失败当作正常回复 | 比较返回错误与测试给定的错误 |
| 17 | 不配置模型密钥，向 `POST /v1/chat` 提交 4.2 的请求 | HTTP 200，JSON 包含 4.2 的六个字段，正文确实回显了追问 | 通过 Gin 路由测试，再启动服务用 `curl` 核对 |
| 18 | 向同一路由提交 `{}`、空列表、非法角色或空正文 | 每个请求都返回 422，错误指出字段，Provider 调用次数均为 0 | 进程内计数测试，另用 `curl` 检查 `{}` |
| 19 | 请求原有 `/health` 和 `/docs`，重跑测试 | 健康检查仍返回 `{"status":"ok"}`，文档保留旧入口并说明聊天用法 | 本机 HTTP 和全量测试 |

## 4.4 技术设计

### 同一条追问经过哪些地方？

请求按下面的顺序处理。实际开发从消息格式开始，依赖它的 HTTP 路由最后才写。

```text
调用方提交四条消息
  → Gin 解码为 ChatRequest，检查 messages，校验失败就返回 422
  → ChatService 开始计时，调用 ModelProvider.Complete
  → MockProvider 倒着找 user，按固定格式回显“那订单导出会受影响吗？”
  ← ProviderResult 带回正文、模型名与模拟用量
  ← ChatService 加上本次编号和耗时，得到 ChatResponse
  ← Gin 返回 HTTP 200 和 JSON
```

为什么多放一个 `ModelProvider` 接口？假如在 Gin 里直接拼出“Mock 回复”，即使聊天服务漏传了整段历史，接口也可能看起来正常。让 Gin 只负责收发 HTTP，把回复规则交给传入的 Provider，我们就能单独检查消息有没有传对。换成另一种实现时，聊天服务仍按同一个约定调用。

### 四个结构体各自传递什么？

| 结构体 | 在这次追问中装什么 | 为什么单独定义 |
| --- | --- | --- |
| `ChatMessage` | 如 `user` 说的“那订单导出会受影响吗？” | 一条消息对应一个说话者和一段原文，可以在下一轮当作历史消息 |
| `ChatRequest` | 按顺序放入四条消息，本次未指定模型 | 模型选择作用于整次请求，多句话只需指定一次 |
| `ProviderResult` | Mock 返回的正文、模型名 `mock-1` 和模拟用量 11、25 | 让不同模型实现都交回相同的内部字段，调用方无需了解厂商的 JSON |
| `ChatResponse` | 对外提供回答、模型名、两项用量、`run_id` 和 `latency_ms` | 编号和耗时由网关掌握。单独列出对外字段，以后增加内部字段也不会自动暴露给前端 |

后两种结构重复列出了四个字段，组装响应时要显式赋值。这个取舍让我们可以分别修改内部结果与前端协议。任务 1 的测试用手写的结果核对字段。任务 4 由聊天服务生成编号、测量耗时。

### 怎样取得完整回答和逐段文本？

`ModelProvider` 约定两种调用方式。任务 2 先用一份测试专用的固定回答演示怎么调用，任务 3 再让回复随用户输入变化。下面保留第 4 课的签名。[第 5 课任务 2](05-接入OpenAI兼容服务.md#56-任务-2-传递生成参数)已在两个方法的 `model` 后增加 `generation GenerationConfig` 参数。

```go
type ModelProvider interface {
    Complete(ctx context.Context, messages []ChatMessage, model *string) (ProviderResult, error)
    Stream(ctx context.Context, messages []ChatMessage, model *string, emit func(string) error) error
}
```

两个方法都接收 `req.Messages` 和 `req.Model`。四条消息原样传入，省略模型名时传 `nil`。请求校验由调用方在传入前完成，编号和耗时仍由网关记录。

- **等整句**　任务 2 的 `exampleProvider.Complete` 返回结果和错误。先检查错误，成功后从 `result.Text` 读到“公告未列出受影响的调用方。”，还能读到模型名和用量。
- **边生成边读**　`emit` 是调用方提供的接收函数。讲义用 Python 异步迭代器逐段交付文本，这里用 Go 同步回调。Provider 先调用 `emit("公告未列出")`，等它成功返回，再调用 `emit("受影响的调用方。")`。每段只包含新内容。这样无需另开协程管理通道，代价是接收方慢时，下一段也要等。`Stream` 只返回结束时的错误，正常结束为 `nil`。
- **中途停止**　调用方通过 `context.WithCancel` 得到 `ctx` 和 `cancel`。第一段到达时调用 `cancel()`，实现应在下一段之前发现 `ctx.Err()`，停止并返回 `context.Canceled`。回调自身报错也要停止并返回该错误。已经收到的第一段仍可见，不能当成完整回答。

### 任务拆解

从第 2 课的代码起步，按 1～5 的顺序开发。使用当前项目时，已完成的任务直接读代码、运行测试就可以。每次只复制一段指令，核对验收结果后再继续。

| 任务 | 要回答的问题 | 验收编号 | 当前进度 |
| --- | --- | --- | --- |
| [1 · 对话数据](#45-任务-1--定义聊天数据结构并校验请求) | Go 能按顺序读出整段对话吗？ | 1～4 | 进程内已通过 |
| [2 · 调用约定](#46-任务-2--定义-modelprovider-接口) | 调用者怎样接收完整回答或片段，怎样中途停止？ | 5～8 | 测试实现已通过 |
| [3 · 本地 Mock](#47-任务-3--让-mockprovider-回显最后一条用户消息) | 回显的确实是最后一句用户消息吗？ | 9～13 | 离线测试已通过 |
| [4 · 聊天服务](#48-任务-4--让-chatservice-组装一次回答) | 怎样替换 Provider，并给这次回答加上编号和耗时？ | 14～16 | 进程内已通过 |
| [5 · HTTP 接口](#49-任务-5--让-gin-接收-post-v1chat) | 客户端能拿到回答吗？无效请求会被拦下吗？ | 17～19 | 进程内与本机 HTTP 已通过 |

## 4.5 任务 1 · 定义聊天数据结构并校验请求

**从零练习时先做这一步。** 前置条件是第二课的 Go 测试通过、第三课的协议已经明确。在 `apps/api` 新增 [chat.go](../../../apps/api/chat.go) 和 [chat_test.go](../../../apps/api/chat_test.go)，交付四个结构体、请求校验和测试，覆盖验收 1～4。无需修改路由或安装新依赖。

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 4 课任务 1。apps/api 已有 Gin 健康检查和文档入口。
先介绍 ChatMessage、ChatRequest、ProviderResult、ChatResponse 的分工，列验收规则，先测再实现。
只做四个结构体、请求校验和测试，不接 HTTP、Mock 或真实模型。已有实现先回归。
按顺序传入 system“只依据原文作答。”、user“订单接口会移除哪个字段？”、
assistant“buyer_name”、user“ 那订单导出会受影响吗？\n”。
保留开头空格和末尾换行。模型名可省略、传 null 或指定。缺少消息、非法角色或空串正文要指出错误字段。
响应包含 text、model、input_tokens、output_tokens、run_id、latency_ms，未知用量是 null，零是 0。
运行聊天专项、全量测试和 go vet，报告代码位置、执行目录、命令和逐项结果。
```

### 代码讲解

1. 先读 `TestChatRequestHistory`。Go 的 `json.Unmarshal` 根据字段标签把四句话解码到 `Messages` 切片。请求里的 `Model` 用 `*string`，这里是 `nil`。结果里的 `Model` 用 `string`，表示实际使用的模型。
2. 再读 `ChatRequest.Validate`。Go 解码不会自动执行讲义里 Pydantic 的最小长度和角色限制，调用方要显式调用这个方法。它先检查列表，再逐条检查角色和正文。把第二条的角色改为 `tool`，错误会指向 `messages[1].role`，因为下标从 0 开始。
3. 最后读 `TestChatResponseJSON`。测试手动把 `ProviderResult` 的字段填入 `ChatResponse`。两个用量各用一个 `*int`，而且响应字段不加 `omitempty`。所以即便只知道输入用量为零，前端仍能同时读到 `"input_tokens": 0` 和 `"output_tokens": null`。

### 实际验收

从项目根目录进入 Go 模块运行。

```sh
cd apps/api
go test -count=1 -v -run '^TestChat' .
go test -count=1 ./...
go vet ./...
```

| 编号 | 进程内实测 | 结论 |
| --- | --- | --- |
| 1 | 四句话顺序、角色、空格和换行均保留。省略和显式 `null` 得到 `nil`，指定 `demo-a` 时值一致 | 通过 |
| 2 | 8 组非法输入均报出对应字段，包括第二条消息的角色和正文错误。单个空格通过 | 通过 |
| 3 | 两项都未知、仅输入为零、仅输出为零、输入 80 且输出 24 四组响应均与预期一致，含编号和耗时 | 通过 |
| 4 | `TestHealth`、`TestDocs`、`TestRouting` 及聊天测试全部通过，`go vet` 无报错 | 通过 |

## 4.6 任务 2 · 定义 ModelProvider 接口

任务 1 已验证聊天数据能正确读写。现在只在 `apps/api` 增加 [provider.go](../../../apps/api/provider.go) 和 [provider_test.go](../../../apps/api/provider_test.go)，用只参与测试编译的实现验证两种调用方式和取消，覆盖验收 5～8。

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 4 课任务 2。apps/api 已有 ChatMessage、ChatRequest 和 ProviderResult。
先说明 ModelProvider 各方法的用途，列验收规则，先写测试再定义接口。已有实现先回归。
两个方法都接收 context.Context、有序消息和可选模型名。Complete 返回 ProviderResult 和错误，
Stream 通过 func(string) error 逐段交付新增文本并返回错误。只在测试里提供固定回答。
输入“那订单导出会受影响吗？”，依次交付“公告未列出”和“受影响的调用方。”，拼接后与完整回答一致。
验证预先取消、首段取消和回调报错都能停止。不新增 Mock、聊天服务或 HTTP 路由，不接真实模型。
运行专项、全量测试和 go vet，报告接口和测试的位置、命令、结果及验证边界。
```

### 代码讲解

1. 读 `TestModelProvider` 的 `var provider ModelProvider = exampleProvider{}`。Go 编译器在赋值时检查两个方法的签名。下面的调用只使用接口提供的方法。
2. 在 `complete and stream` 中找到 `deltas = append(deltas, delta)`。这行在接收函数里，每到一段就执行一次。测试分别检查片段顺序和拼接结果，能发现一次发完整句或重复发送前文的问题。
3. 在 `cancel after first delta` 中找到 `cancel()`，再回到 `exampleProvider.Stream` 的循环。第二次进入循环时，`ctx.Err()` 已经有值，所以第二段不会发出。另一个用例让接收函数直接返回写入错误，检查这个错误能否传回调用方。

接口只规定方法签名。具体实现要主动检查取消信号，并把 `ctx` 传给可能阻塞的操作。若回调自己阻塞，它也要配合取消，`cancel()` 无法强制打断正在执行的代码。

### 实际验收

从项目根目录进入 Go 模块运行。

```sh
cd apps/api
go test -count=1 -v -run '^TestModelProvider$' .
go test -count=1 ./...
go vet ./...
```

| 编号 | 进程内实测 | 结论 |
| --- | --- | --- |
| 5 | 接口赋值通过。完整回答符合预期，模型名为 `demo-a`，两项用量均为 `nil` | 通过 |
| 6 | 依次收到“公告未列出”和“受影响的调用方。”，拼接后与给定回答一致，流正常结束 | 通过 |
| 7 | 预先取消时两个方法均返回 `context.Canceled`，回调 0 次。首段取消和回调报错时分别返回取消错误和写入错误，回调均为 1 次 | 通过 |
| 8 | 模块全量测试和 `go vet` 通过 | 通过 |

## 4.7 任务 3 · 让 MockProvider 回显最后一条用户消息

任务 2 的 `exampleProvider` 对任何问题都给出同一句话。如果聊天服务误传了第一轮问题，测试很难发现。现在沿用已有接口，在 `apps/api` 新增 [mock_provider.go](../../../apps/api/mock_provider.go) 和 [mock_provider_test.go](../../../apps/api/mock_provider_test.go)，覆盖验收 9～13。

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 4 课任务 3。只在 apps/api 基于已有 ModelProvider 实现
MockProvider 和测试。先列验收规则，先写测试确认失败，再实现。已有实现先回归。
依次传入用户的“你好”“再见”和助手的“好的”，应回复“Mock 回复：我收到了『再见』”。
模型名默认 mock-1，允许指定。用最后一条用户消息和完整回复的 Unicode 码点数模拟用量，此例为 2 和 16。
重复调用应得到相同结果，流式输出每 30 毫秒交付一个码点，拼接后与普通回复一致。
覆盖订单追问、空格和换行、无用户消息、取消、超时和回调失败。不访问外部网络，不依赖密钥，
不新增聊天服务和 HTTP 路由。报告查找最后一条用户消息的位置、离线测试命令和回归结果。
```

### 代码讲解

1. 从 `MockProvider.Complete` 的倒序循环读起。假设列表以助手的“好的”结尾，先跳过这条消息，再遇到用户的“再见”就停止。这样既能避开尾部其他角色，也不会被更早的“你好”覆盖。沿用讲义约定，没有 `user` 时回复“Mock 回复：我收到了『』”。
2. `Complete` 把找到的原文放进固定格式。模型名为 `nil` 或空串时使用 `mock-1`。“再见”有 2 个 Unicode 码点，带前缀和引号的完整回复有 16 个。Go 的 `len` 对字符串统计字节，这里用 `utf8.RuneCountInString` 对齐讲义里的 Python 字符数。这些模拟用量不能用于计费。
3. `MockProvider.Stream` 先调用 `Complete`，再用 `range` 逐个读出字符，每个字符交给 `emit` 一次。两种调用共用回复规则。用 `select` 同时等定时器和 `ctx.Done()`，因此取消时可以提前退出等待。接收方报错时直接把错误交还调用方。

回到 4.2 的追问。原句有 11 个码点，完整回复有 25 个。边界用例多了一个空格和一个换行，输入和输出就分别变成 13 和 27。下面用 JSON 字符串显示这个差别，换行仍然在右引号之前。

```json
"Mock 回复：我收到了『 那订单导出会受影响吗？\n』"
```

### 实际验收

在依赖已缓存的本机，从项目根目录进入 Go 模块。专项测试用 `testing/synctest` 的虚拟时钟验证间隔和超时。最后一条命令在 macOS 上禁止测试进程访问网络，并用空环境运行。

```sh
cd apps/api
go test -count=1 -v -run '^TestMockProvider' .
go test -count=1 ./...
go vet ./...
GOPROXY=off GOTOOLCHAIN=local go test -count=10 -run '^TestMockProvider' -exec "/usr/bin/sandbox-exec -p '(version 1) (allow default) (deny network*)' /usr/bin/env -i" .
```

| 编号 | 进程内实测 | 结论 |
| --- | --- | --- |
| 9 | 5 组输入各调用两次，回复均稳定。末尾是助手时也选中“再见”。4.2 主例和带空白的边界用例分别匹配各自原文 | 通过 |
| 10 | 默认和空串均得到 `mock-1`，指定 `mock-custom` 时保留。主例用量为 11 和 25，带空白时为 13 和 27，仅有系统消息时为 0 和 14 | 通过 |
| 11 | 每段都是一个有效 Unicode 码点。虚拟间隔均为 30 毫秒，5 组拼接结果与完整回复一致，包含中文和 🌏 | 通过 |
| 12 | 预先取消或第 10 毫秒超时都没有输出。首字符后取消或写入失败都只回调一次，并返回对应错误 | 通过 |
| 13 | 禁网、空环境下专项连续 10 轮通过。模块全量测试与 `go vet` 通过 | 通过 |

## 4.8 任务 4 · 让 ChatService 组装一次回答

**前置条件与交付物（验收 14～16）**　任务 3 已经能生成正文。现在把同一句追问发两次，回答完全一样，日志里怎样分清是哪一次？在 `apps/api` 增加[聊天服务](../../../apps/api/chat_service.go)和[进程内测试](../../../apps/api/chat_service_test.go)，让每次成功调用都有自己的编号和耗时。

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 4 课任务 4。apps/api 已有 ChatRequest、ProviderResult、
ChatResponse、ModelProvider 和 MockProvider。只实现 ChatService 和对应测试，不改路由，不接外部服务。
先讲清 Provider 与服务各自负责什么，列验收规则，再写 TestChatService 相关测试并运行，最后实现。
由外部传入 ModelProvider。对已校验的请求，把上下文、原始消息和可选模型名传给 Complete 一次。
输入取自 docs/guide/01-llm-gateway/04-用Provider隔离模型服务.md 第 4.2 节的请求，
四条消息中最后一条 user 是“那订单导出会受影响吗？”，省略模型名。
预期 text 为“Mock 回复：我收到了『那订单导出会受影响吗？』”，模型为 mock-1，模拟用量为 11 和 25。
保留 Provider 返回的模型名和用量，生成非空 run_id，记录实际 latency_ms。重复请求编号不同，耗时非负。
再换成测试实现，检查传入的消息及指定模型名，验证用量未知与零的区别，以及调用失败时能返回错误。
运行专项、全量测试和 go vet。指出注入 Provider、调用、计时和组装响应的代码位置，按规则报告实测结果。
```

### 代码讲解

1. **外部选择 Provider。** `NewChatService(provider ModelProvider)` 把传入的实现保存在服务中。传入 Mock 时，回答会复述订单追问。换成任务 2 的测试实现时，回答变为“公告未列出受影响的调用方。”。两次都执行同一个 `Chat` 方法。
2. **传入整段对话。** 测试里的 `orderChatRequest` 先校验 4.2 的请求。`Chat` 调用一次 `Complete`，将上下文、四条消息和 `nil` 模型名原样交给 Mock。第 5 课起还会传入默认生成参数。倒序找最后一句和选择 `mock-1` 都由 Mock 完成。
3. **测量调用耗时。** 调用前记录 `time.Now()`，返回后用 `time.Since(started).Milliseconds()` 取经过的整毫秒数。本地 Mock 不到一毫秒时结果为 0。测试另用 `testing/synctest` 的虚拟时钟，让替换的 Provider 等待 37 毫秒，检查服务是否真的计时。
4. **区分成功和失败。** 出错时直接返回空的 `ChatResponse` 和原错误。成功时把 `ProviderResult` 的正文、实际模型名和两个用量指针放进响应，保留未知与零的区别。服务补上耗时，并用 Go 标准库的 `crypto/rand.Text()` 生成随机字符串作为 `run_id`。本课只要求编号非空、重复请求能区分，无需额外引入 UUID 依赖。

### 实际验收

在 `apps/api` 运行以下命令。专项测试实际执行了三个用例。

```sh
go test -count=1 -v -run '^TestChatService' .
go test -count=1 ./...
go vet ./...
```

| 编号 | 测试与进程内实测 | 结论 |
| --- | --- | --- |
| 14 | `TestChatServiceMock` 连续提交两次 4.2 的请求。每次调用一次 `Complete`，都返回“Mock 回复：我收到了『那订单导出会受影响吗？』”、`mock-1` 和 11、25。两次编号非空且不同，本次均为 0 毫秒 | 通过 |
| 15 | `TestChatServiceProvider` 收到相同上下文、四条原始消息和 `requested-model`。响应采用实际模型 `demo-a` 和测试实现的正文，JSON 中 `input_tokens` 为 `null`，`output_tokens` 为 `0`。虚拟等待 37 毫秒，记录 37 毫秒 | 通过 |
| 16 | `TestChatServiceProviderError` 让 Provider 同时返回部分正文和错误。只调用一次，调用方收到原错误和空响应 | 通过 |

模块全量测试和 `go vet` 均通过。这里直接在 Go 进程内调用服务，HTTP 状态码与请求校验拦截见任务 5。

## 4.9 任务 5 · 让 Gin 接收 POST /v1/chat

**前置条件与交付物（验收 17～19）**　任务 4 已验证服务能组装回答。现在把它接到 Gin，在 `apps/api` 注册路由、实现请求处理函数、更新本地说明页和测试。保留第二课的健康检查和原有路由行为。

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 4 课任务 5。apps/api 已有 Gin、ChatRequest.Validate、
ChatService 和 MockProvider。只接通 POST /v1/chat 完整回复，更新本地 /docs 和测试。
不要调用外部模型，不做 SSE 或生成参数。先讲清请求经过哪些函数，列出验收规则。
先写经过 Gin 路由的 TestChatHTTP 相关测试，确认能发现路由缺失，再实现并复测。
发送 {"messages":[{"role":"user","content":"你好"},{"role":"user","content":"再见"}]}，
应返回 HTTP 200 和 JSON。text 为“Mock 回复：我收到了『再见』”，model 为 mock-1，
input_tokens 为 2，output_tokens 为 16，run_id 非空，latency_ms 非负。
提交 {}、空消息列表、非法角色或空正文，应返回 422，指出错误字段。用计数测试证明无效请求未调用 Provider。
运行全量测试和 go vet，回归 /health 与 /docs。启动本机服务，不传模型密钥，
用 docs/guide/01-llm-gateway/04-用Provider隔离模型服务.md 第 4.2 节的请求和 {} 分别验证 200 和 422，然后停服。
报告代码位置、命令、状态码、响应和调用次数，分开说明进程内测试与本机 HTTP 各自验证了什么。
```

### 代码讲解

1. 先读 [main.go](../../../apps/api/main.go) 的 `newHandler`。启动时传入 `MockProvider{}`，由 `newHandlerWithProvider` 创建聊天服务，把 `chatHandler` 注册到 `POST /v1/chat`。测试可以在同一个路由构建函数里换入带计数器的 Provider。
2. 在 [chat_http.go](../../../apps/api/chat_http.go) 中跟着 `{}` 走一遍。第一次 `Decode` 读到一个对象，第二次应读到 `io.EOF`，说明后面没有其他 JSON。此时 `req.Messages` 仍为空。`req.Validate()` 返回带字段名的错误，处理函数写出 422 后立即返回。少了这个 `return`，客户端即使收到 422，后面也可能继续调用模型。
3. 再看 4.2 的请求。校验通过后，`service.Chat(c.Request.Context(), req)` 把请求上下文和四条消息交给[聊天服务](../../../apps/api/chat_service.go)。[MockProvider.Complete](../../../apps/api/mock_provider.go) 找到最后的追问，服务补上编号与耗时。Gin 将 `ChatResponse` 一次写为 200 JSON。如果服务返回错误，处理函数返回 500 和通用提示，不把内部错误发给调用方。
4. 最后看 [chat_http_test.go](../../../apps/api/chat_http_test.go)。`postChat` 用 `httptest` 构造请求交给 Gin 的 `ServeHTTP`。有效订单请求能让计数器记录 1 次，证明计数器确实接到了调用。每个无效输入都使用新的计数器，检查返回 422 的同时还要确认调用次数为 0。

### 实际验收

在 `apps/api` 运行。前两条分别检查聊天路由和已有入口。

```sh
go test -count=1 -v -run '^TestChatHTTP' .
go test -count=1 -v -run '^(TestHealth|TestRouting|TestDocs)$' .
go test -count=1 ./...
go vet ./...
```

| 编号 | 进程内实测 | 结论 |
| --- | --- | --- |
| 17 | “你好、再见”返回 200，正文为“Mock 回复：我收到了『再见』”，模型 `mock-1`，用量 2 和 16。订单追问返回 200 和 4.2 的完整回答，用量 11 和 25。两组均有非空编号和非负耗时。计数器记录订单请求调用 `Complete` 1 次，四条消息和请求上下文均传到 Provider | 通过 |
| 18 | `{}` 与空列表都指向 `messages`，第二条角色为 `tool` 时指向 `messages[1].role`，第一条正文为空串时指向 `messages[0].content`。四组均返回 422，各调用 0 次 | 通过 |
| 19 | `TestHealth`、`TestRouting`、`TestDocs` 通过。原有 HEAD、404 和 405 行为保留，说明页增加了可复制的聊天请求和 200、422 示例。模块全量测试和 `go vet` 通过 | 通过 |

另外，损坏的 JSON 和在合法请求后追加第二个对象都得到 422，调用 0 次。让测试 Provider 主动返回错误时，调用 1 次，得到 500 和 `{"error":"chat failed"}`。

## 4.10 整课验收

**本机 HTTP 已通过。** 这次让独立的 `curl` 进程通过本机端口提交同一段对话，验证实际启动配置、请求和响应。调用次数由 4.9 的进程内测试验证。

在依赖已缓存的本机，从项目根目录进入后端并启动服务。用空环境启动，只传入路径、用户目录和两个离线构建选项，不传入模型密钥。

```sh
cd apps/api
env -i PATH="$PATH" HOME="$HOME" GOPROXY=off GOTOOLCHAIN=local go run .
```

在另一个终端运行下面的命令。把与 4.2 完全相同的第一条请求发送两次，比较两次的 `run_id`。再提交缺少 `messages` 的 `{}`，最后检查旧入口。

```sh
curl -i http://127.0.0.1:8000/v1/chat \
  -H 'Content-Type: application/json' --data-binary @- <<'JSON'
{
  "messages": [
    {"role": "system", "content": "只依据原文作答，缺少的信息请明确说明。"},
    {"role": "user", "content": "订单接口将在下月移除 buyer_name 字段。请用一句话概括变更，并说明影响哪些调用方。"},
    {"role": "assistant", "content": "订单接口下月将移除 buyer_name 字段，公告未列出受影响的调用方。"},
    {"role": "user", "content": "那订单导出会受影响吗？"}
  ]
}
JSON

curl -i http://127.0.0.1:8000/v1/chat \
  -H 'Content-Type: application/json' -d '{}'
curl -i http://127.0.0.1:8000/health
curl -i http://127.0.0.1:8000/docs
```

| 检查 | 应该看到什么 | 实测 |
| --- | --- | --- |
| 订单追问 | 两次 200，回答与 4.2 一致，编号不同且耗时非负 | 通过。两次都回显“那订单导出会受影响吗？”，模型 `mock-1`，用量 11 和 25，耗时均为 0 毫秒。两次编号分别以 `6PAG6N` 和 `3267Y3` 开头 |
| 缺少消息 | 422，错误指向 `messages` | 通过。收到 `{"error":"messages must contain at least one message"}`。另测空列表、非法角色、空正文，也都返回 422 和相应字段 |
| 无密钥启动和旧入口 | `/health` 与 `/docs` 返回 200，能按说明页的示例发出请求 | 通过。健康检查返回 `{"status":"ok"}`。从响应 HTML 取出“你好、再见”请求体复测，收到 200、回显“再见”和用量 2、16 |

回到启动服务的终端按 Ctrl+C 停服。本次停服后确认 8000 端口没有监听进程，再次请求 `/health` 已无法连接。

## 4.11 学习总结

这次可以从两个角度回答开头的问题。本机 HTTP 响应表明用户收到了最后一句追问的回显。进程内记录的参数进一步证明，Provider 收到了全部四条消息，而且无效请求在调用前就被拦下了。

本课验证了本地 Mock 的完整回复。它只能复述问题，无法判断订单导出是否受影响。HTTP 没有接入流式输出或生成参数。[第 5 课](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-05-openai-compatible-provider.html)再把 Mock 换成真实服务，观察同一个聊天接口如何处理厂商协议、用量缺失和请求失败。
