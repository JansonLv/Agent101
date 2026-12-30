# 第 5 课 · 接入 OpenAI 兼容服务

[学习目录](../README.md) · [上一课](04-用Provider隔离模型服务.md) · [原讲义](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-05-openai-compatible-provider.html)

**已完成 · A1～A14 全部通过。** 同一份订单追问，Mock 回显最后一句，真实模型指出公告缺少判断依据。见[整课验收](#511-整课验收)中的请求、两次实测和复现方法。

## 5.1 需求背景

> 那订单导出会受影响吗？

[第 4 课的本机验收](04-用Provider隔离模型服务.md#410-整课验收)里，服务收到了四条消息，最后回复“Mock 回复：我收到了『那订单导出会受影响吗？』”。我们确认了最后一句没丢。现在希望模型读完前面的订单公告，再回答这个问题。

先做个预测。假如在请求里加上 `"generation":{"max_output_tokens":128}`，仍然得到 HTTP 200，能说明这次回答最多生成 128 个 Token 吗？

第 4 课的 `ChatRequest` 只有 `Messages` 和 `Model`，解码时会忽略多出来的 `generation`。本课任务 2 增加了这个字段，Mock 仍然回显相同的文字。想分辨参数有没有传到 Provider，需要在调用处记录它实际收到的值。

本课要学会验证两件事。第一，**模型服务实际收到了什么**，包括四条消息和输出上限。第二，**用户最终收到了什么**，包括回答、用量，或一次能查到原因的失败。

## 5.2 功能需求

继续使用 `POST /v1/chat`。本课只给[上一课的订单对话](04-用Provider隔离模型服务.md#42-功能需求)加一个输出上限。先不指定模型，让服务端选。

```json
{
  "messages": [
    {"role": "system", "content": "只依据原文作答，缺少的信息请明确说明。"},
    {"role": "user", "content": "订单接口将在下月移除 buyer_name 字段。请用一句话概括变更，并说明影响哪些调用方。"},
    {"role": "assistant", "content": "订单接口下月将移除 buyer_name 字段，公告未列出受影响的调用方。"},
    {"role": "user", "content": "那订单导出会受影响吗？"}
  ],
  "generation": {"max_output_tokens": 128}
}
```

- **本地练习**　不配密钥也能启动。用 Mock 时，仍然回显最后一句，模型名为 `mock-1`，模拟用量为 11 和 25。删去整个 `generation` 后，上一课的请求继续可用。
- **切换模型**　只改服务端配置并重启，客户端原样重发。先用 `GET /health` 查看当前 Provider，再向 `POST /v1/chat` 取完整回答。客户端不用保管厂商密钥。
- **调用失败**　自己填错参数时，能知道要改哪个字段。模型服务出错时，能拿到错误码和本次编号，不会收到伪装成成功的 Mock 回复。

假设测试用的模型服务给出了下面这句回答，网关成功时应交回六个字段。这里的模型名、用量、编号、耗时都是**示例数据**。

```json
{
  "run_id": "run-demo-05",
  "text": "公告未说明订单导出是否依赖 buyer_name，暂时无法判断。",
  "model": "demo-a-v2",
  "input_tokens": 80,
  "output_tokens": 24,
  "latency_ms": 37
}
```

真实模型可能换一种措辞。回答中提到 `buyer_name`，说明它可能利用了前文。要确认四条消息都没丢，要检查发出的请求。要确认订单导出是否受影响，还需要代码或依赖清单。

**“OpenAI 兼容”指什么？** 本课选用 OpenAI 的 Chat Completions 文本协议。只要模型服务接受这套请求格式、按约定返回回答，就可以复用同一个 Go 实现。即便接口路径相同，不同模型支持的参数也可能有差别。

**本课范围**　在 Go 里读取模型服务返回的流式片段，对外的 `/v1/chat` 继续一次返回完整 JSON。暂不接 Responses、工具调用、自动重试、降级或面向浏览器的流式接口。

## 5.3 验收标准

下表都是开发前的预期。每项的实测位置在对应任务末尾。

| 编号 | 前置条件与操作 | 可观察的预期结果 | 验证方法 |
| --- | --- | --- | --- |
| A1 | 先在空目录和干净环境中读取配置，再让环境变量与临时 `.env` 给出不同值 | 无配置时选 `mock`、默认模型 `mock-1`、超时 30 秒。进程环境优先于文件，文件优先于默认值。`.env` 被忽略，模板可跟踪 | 临时目录、隔离环境测试和 Git 忽略检查 |
| A2 | 指定未知 Provider、非法超时，或真实模式缺地址或密钥 | 配置失败，指出字段，不打印密钥，不创建上游请求 | 表驱动测试，用假密钥检查错误文本，任务 6 再查启动入口 |
| A3 | 依次提交旧请求、5.2 的请求、显式 `temperature: 0` | 两种 Provider 方法均能接收生成参数。旧请求取 0.2、1、512，主例取 0.2、1、128，显式的 0 被保留。Mock 回复不变 | 记录 `Complete` 入参，直接测 `Stream`，回归 Mock |
| A4 | 提交边界值、越界参数、值为 `null` 的生成参数、空串或过长模型名、缺少消息的 `{}` | 合法边界和 `model: null` 通过。非法请求返回 422，指出字段，Provider 调用 0 次 | Gin 测试比较状态、错误字段和计数 |
| A5 | 用 5.2 调用 `Complete`，再显式指定模型，基础地址带或不带末尾斜杠 | 每次只发一个带鉴权的 POST，路径正确，四条消息原样有序，模型选择正确，`max_tokens=128`，`stream=false` | 本机假上游读取请求头并解码请求体 |
| A6 | 假上游返回 5.4 的回答，再分别省略模型、用量，或返回数字 0 | 正文和实际模型名正确。缺模型时沿用请求所选模型。两项用量独立保留未知与零 | 任务 3 对照 `ProviderResult`，任务 6 核对最终 JSON 的 `null`、`0` |
| A7 | 模拟超时、连接失败、HTTP 429、坏 JSON、空候选、非字符串正文，另试调用前取消 | 已发起的调用仅尝试一次，按 5.4 分类返回错误，无成功结果。预先取消时尝试 0 次，保留上下文错误 | 假上游核对请求，连接失败及预取消用可控的 HTTP 传输层计数 |
| A8 | 同一输入调用 `Stream`，依次发送控制帧、两段正文、结束标记和多余文本 | 发出 `stream=true` 的等价请求。只依次交付两段增量，收到 `[DONE]` 就结束 | 假上游分段发送，检查首段交付时机、回调列表和拼接结果 |
| A9 | 模拟流式 HTTP 错误、超时、坏 JSON、取消请求，或让首个回调报错 | 上游错误沿用 A7 分类。取消和接收失败立即停止，保留对应错误，无后续回调，释放响应体 | 记录回调次数、返回错误和关闭动作 |
| A10 | 让聊天接口收到四类 Provider 错误，另试普通内部错误 | 前四类返回脱敏的 502，错误码、说明和编号齐全，日志编号相同。普通内部错误仍为通用 500 | Gin 测试捕获响应和日志，搜索假密钥及上游原文 |
| A11 | 分别用两套有效配置创建服务，先只请求 `/health`，再提交主例 | 健康检查给出实际选中的 Provider，上游调用 0 次。聊天分别得到 Mock 和假上游的回答，后者只收到 1 次请求 | 从工厂经过 Gin 到本机假上游，核对调用数及六字段 |
| A12 | 运行全量回归并检查 `/docs`、原有路由 | 健康检查断言已更新，说明页与新行为一致，原有 HEAD、404、405、422 行为保留 | 全量测试、静态检查和本机 HTTP |
| A13 | 用 Mock 启动独立进程，发送 5.2 和 `{}` | 健康检查显示 `mock`，主例 200 且回显追问，缺消息 422 | 按 5.11 用两个终端复现 |
| A14 | 有可用密钥时切换到真实服务，重启后重发同一请求 | 健康检查显示 `openai_compatible`，聊天 200，有非空回答、模型、编号和非负耗时，用量按上游提供情况返回 | 真实 HTTP 联调，单独记录，不能用假上游结果代填 |

## 5.4 技术设计

### 一次提问，两次 HTTP 请求分别由谁发出？

第一次请求由客户端发起。第二次由 Go 服务中的适配器发起。**适配器**负责在我们自己的字段和厂商约定的字段之间转换。选 Mock 时，调用在 Go 进程内就结束了。

```text
启动时    配置 → 工厂选定一个 Provider → 注入 ChatService，同时给健康检查提供名称

提问时    客户端 ── POST /v1/chat ──→ Gin → ChatService → OpenAICompatibleProvider
          适配器 ── POST /v1/chat/completions ──→ 模型服务

返回时    模型服务 ── choices、usage ──→ 适配器 ── ProviderResult ──→ ChatService
          ChatService ── ChatResponse ──→ Gin ── JSON ──→ 客户端
```

第 4 课在 `newHandler()` 里直接传入 `MockProvider{}`。现在，[main.go](../../../apps/api/main.go) 在启动时读取配置，交给[工厂函数](../../../apps/api/provider_factory.go)选择实现。`ChatService` 仍然只调用 `ModelProvider`。切换服务需要重启，换来的好处是每次请求都使用同一份配置，测试也能直接注入可控的实现。

### 顺着 128 追到模型服务

| 经过哪里 | 输入与输出 | 在这里做的原因 |
| --- | --- | --- |
| Gin 和 `ChatRequest` | 读入四条消息和 `max_output_tokens=128`，补齐缺项并校验 | 入口能在产生费用前拒绝错误输入 |
| `ChatService.Chat` | 将上下文、原消息、可选模型和生成参数交给 `Complete` | 服务掌握计时和编号，无需知道厂商的字段名 |
| 适配器 | 省略模型时用配置中的 `demo-a`，把 128 写入 `max_tokens` | 若另一种模型要求 `max_completion_tokens` 或不接受某个采样参数，差异留在适配器里 |
| `ProviderResult` → `ChatResponse` | 从候选回答取出正文，从用量取出 80 和 24，加上编号与耗时 | 128 是允许生成的上限，24 是示例中实际生成的数量 |

模型服务也叫**上游**。假设测试配置的基础地址是 `https://models.example.com/v1/`。去掉末尾斜杠再追加 `/chat/completions`，只保留一个 `/v1`。请求头用 `Authorization: Bearer <测试密钥>` 和 `Content-Type: application/json`。解码后的请求体应当如下。

```json
{
  "model": "demo-a",
  "messages": [
    {"role": "system", "content": "只依据原文作答，缺少的信息请明确说明。"},
    {"role": "user", "content": "订单接口将在下月移除 buyer_name 字段。请用一句话概括变更，并说明影响哪些调用方。"},
    {"role": "assistant", "content": "订单接口下月将移除 buyer_name 字段，公告未列出受影响的调用方。"},
    {"role": "user", "content": "那订单导出会受影响吗？"}
  ],
  "temperature": 0.2,
  "top_p": 1,
  "max_tokens": 128,
  "stream": false
}
```

再让假上游固定返回这份 JSON。试着自己把它还原成 5.2 的响应。

```json
{
  "model": "demo-a-v2",
  "choices": [{"message": {"role": "assistant", "content": "公告未说明订单导出是否依赖 buyer_name，暂时无法判断。"}}],
  "usage": {"prompt_tokens": 80, "completion_tokens": 24}
}
```

检查三个容易写错的地方。正文来自 `choices[0].message.content`，模型优先取返回的 `demo-a-v2`，用量分别来自 `usage.prompt_tokens` 和 `usage.completion_tokens`。删掉 `usage` 后，对外两个字段都应为 `null`。第 4 课的字符计数只用于 Mock。

### 为什么还要做一个假上游？

Mock 能验证 Gin 和聊天服务，却不会发出第二次 HTTP 请求。用 Go 的 `httptest.NewServer` 在本机临时开一个 HTTP 服务，把它的地址交给真正的适配器，就能查看收到的 128，也能让它按需返回 429。这样可以反复验证出错时的行为，无需消耗真实额度。

| 哪里出错 | 适配器交给上层的错误码 | 聊天接口的预期行为 |
| --- | --- | --- |
| 调用方漏传消息或填错参数 | 未进入适配器 | 422，指出字段 |
| 适配器等待模型超过配置时限 | `provider_timeout` | 502，提示模型服务响应超时 |
| 无法连接上游 | `provider_network_error` | 502，提示无法连接模型服务 |
| 上游返回 401、429 或 5xx | `provider_http_error` | 502，可带状态码，不带上游原文 |
| 上游返回 200，但无法解析出回答 | `invalid_provider_response` | 502，提示返回数据无法识别 |

本课先把这些上游故障交给调用方。第 9 课再判断哪些错误值得重试。调用方自己取消请求时，沿用 Go 的 `ctx.Err()`，避免把主动停止记成上游超时。

### 开发顺序

| 从这里进入 | 完成后能独立回答的问题 | 验收 |
| --- | --- | --- |
| [任务 1](#55-任务-1-读取配置) | 没有密钥时怎么练习？配置错了能否尽早发现？ | A1、A2 |
| [任务 2](#56-任务-2-传递生成参数) | 128 能穿过 Gin 和聊天服务吗？ | A3、A4 |
| [任务 3](#57-任务-3-取得完整回答) | 模型服务收到的字段对吗？它返回的 JSON 怎么读？ | A5～A7 |
| [任务 4](#58-任务-4-逐段读取回答) | 模型还在生成时，能先读到第一段吗？ | A8、A9 |
| [任务 5](#59-任务-5-把上游失败告诉调用方) | 调用失败后，怎样用一个编号找到对应日志？ | A10 |
| [任务 6](#510-任务-6-启动时选择模型服务) | 只改配置，原来的接口能切换实现吗？ | A11、A12 |
| [整课验收](#511-整课验收) | 独立启动后，客户端实际能收到什么？ | A13、A14 |

每个任务都保留了开发指令、代码阅读顺序和实测记录。所有 `go` 命令都在 `apps/api` 运行，每个专项都要看到目标用例执行，`[no tests to run]` 不能记作通过。

## 5.5 任务 1 读取配置

**从这里开始，验收 A1、A2。** 第 4 课的服务固定使用 Mock。先在 `apps/api` 交付配置读取、校验、测试和 `.env.example`，同时更新[根目录的忽略规则](../../../.gitignore)。这一步只验证能否得到正确的配置，暂不改变启动行为。

| 配置项 | 含义 | 本课约定 |
| --- | --- | --- |
| `MODEL_PROVIDER` | 选用哪种实现 | 默认 `mock`，另一个可选值是 `openai_compatible` |
| `MODEL_BASE_URL` | 模型服务的基础地址 | 默认空。真实模式必填，按服务约定包含版本路径，末尾不填 `/chat/completions` |
| `MODEL_API_KEY` | 服务端调用模型的凭据 | 默认空。真实模式必填，模板不放真实值 |
| `MODEL_NAME` | 请求省略模型名时的选择 | 原课默认 `mock-1`，切到真实模式时填写可用的模型名 |
| `MODEL_TIMEOUT_SECONDS` | 等待上游的秒数 | 默认 30，允许正小数，拒绝无法解析或非正的值 |

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 5 课任务 1。当前 apps/api 是 Go + Gin，newHandler 固定注入 MockProvider。
先读 docs/guide/01-llm-gateway/05-接入OpenAI兼容服务.md 的 5.5，列 A1、A2 的验收规则，先写 TestSettings 系列测试再实现。
只做 apps/api 的配置加载与校验、测试、.env.example 和根 .gitignore 的 .env 忽略规则。暂不改启动、路由或 Provider。
读取优先级为进程环境、工作目录的可选 .env、默认值。无配置时 MODEL_PROVIDER=mock、MODEL_NAME=mock-1、
MODEL_TIMEOUT_SECONDS=30，MODEL_BASE_URL 和 MODEL_API_KEY 为空。验证环境覆盖文件和 0.5 秒超时。
拒绝未知模式、非法超时，以及 openai_compatible 缺地址或密钥。错误指出字段，不能泄露密钥。
用临时目录、受控环境和假值，不读取或创建我的真实 .env，不访问模型。确认 .env 被忽略且模板可跟踪。
在 apps/api 跑专项、全量测试和 go vet。报告配置入口、首次失败原因、命令及逐项实测，
回填本课任务 1 的代码位置和验收记录，保留后续任务未验证，完成后停下。
```

### 代码讲解

先读 [config_test.go](../../../apps/api/config_test.go) 的 `TestSettingsEnvironmentOverridesFile`。临时文件选了 `openai_compatible`，没给密钥，还把超时写成了 `bad`。进程指定 `MODEL_PROVIDER=mock` 和 `MODEL_TIMEOUT_SECONDS=0.5`。这时应当报错吗？

沿着 [config.go](../../../apps/api/config.go) 的 `loadSettings()` 走一遍。

1. `godotenv.Read(".env")` 把工作目录里的文件读成键值表，不写入进程环境。文件不存在时继续。若文件本身无法读取或解析，只报告文件名，避免把含密钥的原文带进错误。
2. 局部函数 `value` 逐项查询进程环境、文件和默认值。因此有效配置是 `mock`、文件里的 `demo-a` 和 0.5 秒。用 `os.LookupEnv` 可以区分没设置和显式空串。若真实模式下进程把密钥设为空串，就应报缺密钥，不能再取文件里的旧值。
3. 将秒数换算为纳秒，检查能否表示为正的 `time.Duration`，本例得到 500 毫秒。`Settings.validate` 检查最终选中的模式、所需凭据和超时。本例选中了 Mock，无需密钥。

原课用 Python 设置库加载并缓存。这里每次显式调用都返回一份 `Settings`，测试之间不会沿用上一次的配置。任务 1 只实现读取与校验，[任务 6](#510-任务-6-启动时选择模型服务)再把它接到服务启动入口。

### 实际验收

在 `apps/api` 运行。测试的 `setupSettings` 先切换到各自的临时目录，再清除五个配置项并按需写入假值。Git 检查只需要路径，无需创建真实 `.env`。

```sh
go test -count=1 -v -run '^TestSettings' .
go test -count=1 ./...
go vet ./...
git check-ignore -v --no-index .env
git check-ignore -v --no-index .env.example
git ls-files --others --exclude-standard -- .env.example
```

| 编号 | 实测 | 结论 |
| --- | --- | --- |
| A1 | 无配置得到 `mock`、`mock-1`、30 秒，地址和密钥均为空。仅用文件时五项均正确，文件密钥未写入进程环境。覆盖后得到 `mock`、`demo-a`、500 毫秒。`.env` 命中根忽略规则，退出码 0。[模板](../../../apps/api/.env.example)无匹配，退出码 1，Git 可列出该文件 | 通过 |
| A2 | 14 组异常输入均被拒绝。未知模式、缺失或空白的地址或密钥、显式清空密钥、非法或超出时长范围的秒数都指出对应字段。引号不闭合时只报告 `.env` 读取或解析失败。所有错误均未包含测试密钥 | 通过 |

首次运行专项时因 `undefined: loadSettings` 编译失败。实现后 6 个 `TestSettings` 测试函数、全量测试和 `go vet` 均通过。另在 macOS 用以下命令复测 10 轮，测试进程清空环境、禁网并禁止读写项目根目录和模块目录的真实 `.env`，全部通过。

```sh
profile="(version 1)(allow default)(deny network*)(deny file-read* file-write* (literal \"$PWD/.env\") (literal \"${PWD%/apps/api}/.env\"))"
go test -count=10 -run '^TestSettings' -exec "/usr/bin/env -i /usr/bin/sandbox-exec -p '$profile'" .
```

本次只验证 Go 进程内的配置读取与校验。未启动服务，未调用模型。启动入口拒绝错误配置的实测见[任务 6](#510-任务-6-启动时选择模型服务)。

## 5.6 任务 2 传递生成参数

**任务 1 后进行，A3、A4 已通过进程内验收。** 本步扩展聊天请求、校验和 Provider 的两种调用方式。用第 4 课的 Mock 接收生成参数，观察 5.2 的上限 128 能传到哪里。

| 字段 | 省略时 | 合法范围 | 本次怎么用 |
| --- | --- | --- | --- |
| `temperature` | 0.2 | 0～2，含两端 | 调整采样的随机性，0 也是合法设置 |
| `top_p` | 1 | 大于 0 且不超过 1 | 按累计概率限制候选范围 |
| `max_output_tokens` | 512 | 1～8192 的整数 | 本次显式指定 128 |
| `model` | 省略或 `null` 交给 Provider 选择 | 指定时为 1～64 个字符 | 主例使用服务端默认模型 |

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 5 课任务 2。apps/api 已有 ChatRequest、ChatService、Mock 和配置读取。
按 docs/guide/01-llm-gateway/05-接入OpenAI兼容服务.md 的 5.2、5.6 列 A3、A4，先写 TestGeneration 系列测试。
仅在 apps/api 增加 GenerationConfig、请求校验和参数传递，更新 ModelProvider 的 Complete 与 Stream、
Mock、服务、测试实现及所有调用点，保留上下文和 emit 约定。不接上游，不改启动或新增路由。
旧请求默认 temperature=0.2、top_p=1、max_output_tokens=512，只传上限 128 时其余取默认，显式温度 0 不丢。
按 5.6 验证边界。top_p=0、上限 0 或 8193、空串或 65 字符模型名、缺消息均须 422，调用 0 次。
区分省略与 null。model:null 合法，generation:null 或其中某个数值为 null 则返回 422，调用 0 次。
用 orderChatRequest 的四条消息检查 Complete 调用一次、参数和原文不变。直接调用 Stream，验证两种方法都能接收生成参数。
Mock 仍回复“Mock 回复：我收到了『那订单导出会受影响吗？』”，流式片段拼接后与完整回复一致。
在 apps/api 运行专项、全量测试和 go vet。报告默认值在哪里生效、参数到达哪里、首次失败及逐项结果，
回填任务 2 的代码讲解和实测，停在本任务。
```

### 代码讲解

先在 [TestGenerationForwarding](../../../apps/api/generation_test.go) 找到 `order follow-up`，沿用 5.2 的四条消息。假如有人把 128 写死成了 512，Mock 的正文和用量都不会变。哪条断言能发现这个错误？

1. **解码时补齐缺项。** [chatHandler](../../../apps/api/chat_http.go) 调用 `Decode(&req)` 时，Go 会执行 [ChatRequest.UnmarshalJSON](../../../apps/api/chat.go)。`defaultGenerationConfig()` 先准备 0.2、1 和 512。临时结构 `generationInput` 的三个指针分别指向这些值。请求只写了上限 128，另外两个值保留。解码完成后，用三个指针最终指向的值组装 `GenerationConfig`。
2. **调用前拦下非法值。** 显式传 `null` 会清空指针，解码时就能指出字段。传数字 0 则保留这个数字，交给 `ChatRequest.Validate` 按各字段的范围判断。模型名用 Unicode 码点数检查长度。入口拒绝空串，原来[直接调用 Mock 的测试](../../../apps/api/mock_provider_test.go)仍能单独验证它对空串的默认处理。
3. **看 Provider 收到什么。** [ChatService.Chat](../../../apps/api/chat_service.go) 把 `req.generationConfig()` 作为第四个参数交给 `Complete`。如果直接用 Go 构造请求且省略整组参数，该方法也会提供默认值。[recordingChatProvider.Complete](../../../apps/api/chat_service_test.go) 先记录入参再转给 Mock。测试中的 `provider.generation != tc.want` 能发现 128 被换成了 512。
4. **单独验证流式调用。** [ModelProvider](../../../apps/api/provider.go) 的 `Complete` 与 `Stream` 都按值接收生成参数。[MockProvider.Stream](../../../apps/api/mock_provider.go) 把同一份参数交给 `Complete`，再逐字调用 `emit`。测试直接调用 Go 方法检查片段拼接。HTTP 仍只返回完整 JSON。

保留相同的四条消息，只改下面一项，观察错误出现在哪一步。

| 输入变化 | 处理结果 | `Complete` 次数 |
| --- | --- | --- |
| `"generation":{}` | 省略全部字段，使用 0.2、1、512 | 1 |
| `"generation":{"temperature":0}` | 温度允许为 0，实际传入 0、1、512 | 1 |
| `"generation":{"temperature":null}` | 解码时报 `generation.temperature` 错误 | 0 |
| `"generation":{"top_p":0}` | 解码得到 0，范围校验时报 `generation.top_p` 错误 | 0 |

### 实际验收

在 `apps/api` 运行。专项包含 Gin 路由、参数传递、Mock 以及取消和回调失败的回归测试。

```sh
go test -count=1 -v -run '^Test(Generation|Chat|ModelProvider|MockProvider)' .
go test -count=1 ./...
go vet ./...
```

| 编号 | 进程内实测 | 结论 |
| --- | --- | --- |
| A3 | 6 组订单请求均为 200，每次调用一次 `Complete`，上下文和四条消息不变。旧请求与空对象取 0.2、1、512，5.2 取 0.2、1、128，显式温度 0 保留。Mock 回复“Mock 回复：我收到了『那订单导出会受影响吗？』”，模拟用量 11、25。直接调用 `Stream` 拼接得到相同回复 | 通过 |
| A4 | 温度 0 和 2、`top_p` 为 0.01 和 1、上限 1 和 8192、`model: null` 及 1、64 个中文字符的模型名均通过。19 组非法参数或模型名以及原有的缺消息 `{}` 均返回 422，指出字段，调用 0 次 | 通过 |

首次在旧代码上跑 17 组异常输入，16 组错误地返回 200，数字类型的模型名返回 422 但未指出字段。随后补测全零参数与重复的 `top_p`。最终专项、全量测试和 `go vet` 通过，专项在空环境、禁网的 macOS 沙箱中也连续通过 10 轮。

本步已确认 `max_output_tokens=128` 传到了 Go 的 Provider 接口。Mock 不会按这个值截断回复。上游 HTTP 请求中的 `max_tokens=128` 见[任务 3 的实测](#57-任务-3-取得完整回答)。

## 5.7 任务 3 取得完整回答

**依赖任务 1、2，验收 A5～A7。** 在 `apps/api` 交付 `OpenAICompatibleProvider.Complete`、统一的 `ProviderError` 和本机 HTTP 测试。先对具体类型调用 `Complete`。任务 4 实现 `Stream` 后，它才满足整个接口。

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 5 课任务 3。apps/api 已有配置和可传 GenerationConfig 的 ModelProvider。
按 docs/guide/01-llm-gateway/05-接入OpenAI兼容服务.md 的 5.2、5.4 列 A5～A7，先写 TestOpenAIComplete 系列测试。
只在 apps/api 实现 OpenAICompatibleProvider 的完整调用、可复用的请求构造、ProviderError 和测试。
使用 net/http 与 httptest.NewServer，地址为本机测试服务加 /v1 或 /v1/，只用假密钥。不要读真实配置或调用外网。
用四条订单消息、默认模型 demo-a、上限 128，检查 POST /v1/chat/completions、Bearer、JSON、消息顺序、
temperature=0.2、top_p=1、max_tokens=128、stream=false 和显式模型覆盖。不得发送 generation 或 max_output_tokens。
按 5.4 固定响应检查正文、实际模型 demo-a-v2、用量 80/24，再测模型缺失、usage 缺失、单项为 0。
覆盖超时、连接失败、429、坏 JSON、空 choices、正文缺失或类型错误，按 5.4 返回四类错误。传递调用方 ctx，
取消时保留 ctx.Err()，关闭响应体。用可控传输层确认连接失败尝试 1 次、预取消 0 次。
不做 Stream 占位、工厂、HTTP 路由改动、自动重试或降级。
在 apps/api 跑专项、全量测试和 go vet。报告字段转换位置、首次失败、假上游观测和实测结果，
回填任务 3，明确未调用真实模型，停在本任务。
```

### 代码讲解

先看 [TestOpenAICompleteRequest](../../../apps/api/openai_compatible_test.go)。假上游收到的是一份真正的 HTTP 请求。测试把请求体解码后，逐项比较四条订单消息和所有顶层字段。试着找一找，5.2 里的 128 换了什么名字？响应里的 24 又从哪里来？

沿着 [openai_compatible.go](../../../apps/api/openai_compatible.go) 中的 `Complete` 读一遍。

1. `NewOpenAICompatibleProvider` 去掉基础地址末尾的斜杠，再追加 `/chat/completions`。`payload` 优先选请求指定的模型，省略时用配置中的 `demo-a`。它把 `GenerationConfig.MaxOutputTokens` 写入 `completionRequest.MaxTokens`，序列化为顶层 `max_tokens`。本次传入 `stream=false`，任务 4 可以复用同一段转换。
2. `send` 用 `http.NewRequestWithContext` 传递取消信号，加上 Bearer 鉴权和 JSON 请求头。Go 收到 429 时，`client.Do` 可能没有报错。因此先判断 HTTP 状态，失败就关闭响应体并返回 [ProviderError](../../../apps/api/provider.go)。成功时由 `Complete` 负责读取和关闭响应体。
3. `parseCompletion` 检查候选列表，只读第一项的 `message.content`，用响应中的 `demo-a-v2` 填入 [ProviderResult](../../../apps/api/chat.go)。`tokenCount` 分别读取两项用量。128 是请求上限，24 来自响应的 `completion_tokens`。只删掉 `prompt_tokens` 并把 `completion_tokens` 改为 0，就能看到输入用量为 `nil`，输出用量指向 0。

再看 [TestOpenAICompleteTransport](../../../apps/api/openai_compatible_test.go)。连接失败和预先取消时，服务器都可能收不到请求。测试替换了 HTTP 客户端实际发送请求的那一层，在那里计数就能区分一次尝试和零次尝试。用 `testing/synctest` 的虚拟时钟，还能检查调用方 50 毫秒的期限是否早于客户端 500 毫秒的超时生效。

### 实际验收

在 `apps/api` 运行。测试直接构造配置，只用假密钥、本机 `httptest.NewServer` 和可控的 HTTP 传输层。

```sh
go test -count=1 -v -run '^TestOpenAIComplete' .
go test -count=1 ./...
go vet ./...
go test -race -count=1 ./...
```

| 编号 | 本机实测 | 结论 |
| --- | --- | --- |
| A5 | 基础地址以 `/v1` 或 `/v1/` 结尾时，每次只收到一次 `POST /v1/chat/completions`。Bearer 和 JSON 请求头正确，四条消息原样有序。默认模型 `demo-a`，显式指定时为 `demo-b`。主例收到 `temperature=0.2`、`top_p=1`、`max_tokens=128`、`stream=false`，没有 `generation` 和 `max_output_tokens` | 通过 |
| A6 | 正文为“公告未说明订单导出是否依赖 buyer_name，暂时无法判断。”模型为 `demo-a-v2`，用量 80/24。响应缺模型时沿用所选的 `demo-a` 或 `demo-b`。缺用量时两项为 `nil`，单项为 0 时保留该值。输入用量格式错误时仍能读出输出用量 24 | 通过 |
| A7 | 500 毫秒超时返回 `provider_timeout`，连接失败返回 `provider_network_error`，429 返回 `provider_http_error`，坏 JSON、空候选、正文缺失或类型错误返回 `invalid_provider_response`。已发起的请求只尝试 1 次，失败结果为空，错误不含假密钥。预取消尝试 0 次，途中取消和调用方 50 毫秒到期均保留 `ctx.Err()`。成功、HTTP 错误、取消、解析和读取失败时均确认关闭响应体 | 通过 |

首次运行因 `undefined: NewOpenAICompatibleProvider` 编译失败。实现后，6 个专项测试及其 29 个子测试、全量回归、`go vet` 和竞态检测均通过。另在清空环境、仅允许本机出站连接并禁止访问项目真实 `.env` 的沙箱中连续通过 10 轮专项。

本步直接调用 `Complete`，未访问真实模型。将上游错误转换为 502 见[任务 5](#59-任务-5-把上游失败告诉调用方)。用配置切换服务和检查对外 JSON 的 `null` 或 `0` 见[任务 6](#510-任务-6-启动时选择模型服务)。

## 5.8 任务 4 逐段读取回答

**依赖任务 3，验收 A8、A9。** 在同一适配器中补齐 `Stream` 和测试，确认它满足 `ModelProvider`。对外仍只有普通聊天接口。

模型有时会把回答分多次送达。原课用 SSE（Server-Sent Events）传输这些事件。下面是本课要读的最小格式，每个事件各占一行 `data:` 和一个空行。试着先圈出应该传给 `emit` 的内容。

```text
: keep-alive

data: {"choices":[{"delta":{"role":"assistant"}}]}

data: {"choices":[{"delta":{"content":"公告未说明订单导出"}}]}

data: {"choices":[]}

data: {"choices":[{"delta":{"content":"是否依赖 buyer_name，暂时无法判断。"}}]}

data: [DONE]

data: {"choices":[{"delta":{"content":"不应收到"}}]}

```

只有两次回调。第一段到达时就应读到“公告未说明订单导出”。等第二段到达，两段文本连起来恰好是 5.2 的示例回答。最后一条是测试故意追加的，用来发现读到结束标记后还在继续读的错误。

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 5 课任务 4。apps/api 的 OpenAICompatibleProvider 已有 Complete 和 ProviderError。
按 docs/guide/01-llm-gateway/05-接入OpenAI兼容服务.md 的 5.8 列 A8、A9，先写 TestOpenAIStream 系列测试。
仅补 Stream 与对应测试，复用请求构造，使用本机 httptest 假上游和假密钥。确认实现满足 ModelProvider。
对 5.2 的四条消息仍发送 max_tokens=128，改为 stream=true。按 5.8 的事件顺序分批发送并刷新。
在服务端发第二段前确认第一段已经回调，测试设超时避免挂住。忽略注释、角色、空 choices 和空增量，
只按序 emit 两段新文本。遇到 [DONE] 立即成功返回，之后的“不应收到”不得交付。
坏 JSON 返回 invalid_provider_response，非成功 HTTP 和超时沿用任务 3 的分类。测试调用前取消、
首段取消和 emit 报错，保留原错误、停止后续回调并关闭响应体。不加对外 SSE 路由，不访问真实服务。
在 apps/api 跑专项、全量测试和 go vet。报告首次失败、首段时机、回调序列、资源释放依据和逐项结果，
回填任务 4 的阅读位置和实测，停在本任务。
```

### 代码讲解

从 [TestOpenAIStreamDelivery](../../../apps/api/openai_stream_test.go) 开始。测试把 `*OpenAICompatibleProvider` 赋给 [ModelProvider](../../../apps/api/provider.go)，编译器会检查它是否同时实现了 `Complete` 和 `Stream`。沿用四条订单消息，对照 [openai_stream.go](../../../apps/api/openai_stream.go) 看第一段怎样到达调用方。

1. `Stream` 复用[任务 3 的 `payload` 和 `send`](../../../apps/api/openai_compatible.go)，只把流式开关设为 `true`。模型、消息顺序、输出上限和鉴权方式都不变。
2. `ReadBytes` 每次读到换行符就交出一行。跳过注释、空行等没有 `data:` 前缀的行。先识别 `[DONE]`，再把其他数据交给 `parseStreamDelta` 解析，因为结束标记本身无法当作 JSON 解码。
3. `parseStreamDelta` 只读 `choices[0].delta.content`。普通请求缺候选时无法取到完整回答，流中的空候选却可能只是一次用量统计。角色、空增量都跳过。第一段正文“公告未说明订单导出”会原样交给 `emit`，包括正文里可能出现的空格和换行。
4. 原课用异步迭代器交付文字。Go 沿用第 4 课的同步回调，接收方处理完当前片段才继续。回调返回错误时原样交回，调用方取消时返回 `ctx.Err()`。成功取得响应后，`defer resp.Body.Close()` 负责在退出时关闭响应体。非成功 HTTP 状态由 `send` 直接关闭响应体。

**怎么证明第一段真的提前到了？** 假上游发完第一段就刷新，等 `firstReceived` 收到首段文字后才发第二段。发完 `[DONE]` 和多余文本后，服务端保持响应打开，等 `returned` 确认方法已返回。两处等待都设了 2 秒上限。这样，即使最终文字完全正确，先缓存全文或一直等到连接结束也会让测试失败。

### 实际验收

在 `apps/api` 运行。用本机 `httptest.NewServer` 测分批交付，用可控的 HTTP 传输层记录读取和关闭动作。两者都用假密钥。

```sh
go test -count=1 -v -run '^Test(OpenAIStream|ModelProvider)' .
go test -count=1 ./...
go vet ./...
go test -race -count=1 ./...
```

| 编号 | 本机实测 | 结论 |
| --- | --- | --- |
| A8 | 假上游收到一次带鉴权的 `POST /v1/chat/completions`。四条消息原样有序，模型 `demo-a`，采样参数 0.2 和 1，`max_tokens=128`、`stream=true`。第二段发出前已回调“公告未说明订单导出”，随后只收到“是否依赖 buyer_name，暂时无法判断。”两段拼接与 5.2 一致。`[DONE]` 后直接返回，未交付“不应收到” | 通过 |
| A9 | 429、坏 JSON、读取中断、500 毫秒超时分别返回 `provider_http_error`、`invalid_provider_response`、`provider_network_error`、`provider_timeout`。预取消时请求和回调均为 0 次，首段取消或回调报错时均只交付 1 次，保留原错误且不再读取第二段。调用方 50 毫秒到期返回 `context.DeadlineExceeded` | 通过 |

[TestOpenAIStreamFrames、TestOpenAIStreamStops 和 TestOpenAIStreamReadDeadline](../../../apps/api/openai_stream_test.go) 用 `trackedBody` 记录 `Close`。成功、上游错误、取消和回调失败时，已打开的响应体均已关闭。预取消时没有发出请求，也没有响应体。两个超时用 `testing/synctest` 的虚拟时钟验证。

首次运行因 `*OpenAICompatibleProvider` 缺少 `Stream`，无法赋给 `ModelProvider` 而编译失败。补齐方法后，专项、全量测试、`go vet`、竞态检测和 20 轮乱序专项均通过。

本步按原课处理每个事件只有一行 `data:` 的格式。正常读到响应末尾也会结束，读取中断则返回错误。验证止于 Go 回调，未调用真实模型，也没有增加对外 SSE 路由。

## 5.9 任务 5 把上游失败告诉调用方

**依赖任务 3 的错误类型，完成任务 4 后进行，验收 A10。** 交付 Gin 的错误处理和测试。先用已有的注入入口替换 Provider，无需启动真实服务。

用户点击发送后等了很久，页面只提示“聊天失败”，该拿什么查日志？假设是上游超时，客户端应看到 HTTP 502 和类似下面的 JSON。用其中的 `run_id`，就能从服务端日志找到同一次失败。

```json
{
  "code": "provider_timeout",
  "message": "模型服务响应超时",
  "run_id": "run-failed-05"
}
```

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 5 课任务 5。apps/api 已有 ProviderError、ChatService 和 newHandlerWithProvider。
先读 docs/guide/01-llm-gateway/05-接入OpenAI兼容服务.md 的 5.4、5.9，列 A10，先写 TestChatHTTP 系列测试。
只改聊天接口的错误处理、必要的错误响应类型、日志和测试。用注入的测试实现处理 5.2 的订单追问。
依次模拟 provider_timeout、provider_network_error、provider_http_error、invalid_provider_response。
四类均应只调用一次，返回 502 和 code、可读的 message、非空 run_id，服务端记录同一编号与错误码。
用携带假密钥和上游原文的底层错误验证响应、日志均不泄露这些内容。检查被包装的 ProviderError 仍能识别。
保留未知内部错误的通用 500、非法输入 422 且零调用，以及成功响应的六字段。不做重试、降级或真实调用。
在 apps/api 跑专项、全量测试和 go vet。报告首次失败、错误识别位置、编号核对方法和各状态实测，
回填任务 5 的讲解和验收记录，停在本任务。
```

### 代码讲解

两位用户同时问“那订单导出会受影响吗？”，两次调用都超时。两人收到的错误码都叫 `provider_timeout`。怎样查到其中一人的那次请求？沿着[聊天接口](../../../apps/api/chat_http.go)读一遍。

1. `chatHandler` 校验四条消息和生成参数，再调用 [ChatService.Chat](../../../apps/api/chat_service.go)。服务只在成功时生成回答编号。调用失败时，服务把原错误交回，接口转到 `writeChatError`。
2. `errors.As` 会沿错误链查找 [`*ProviderError`](../../../apps/api/provider.go)。即使外层加了“调用失败”这样的说明，仍能识别里面的上游错误。单凭一段错误文字包含 `provider_timeout`，不能把普通内部错误当成上游超时。
3. `publicProviderMessages` 只给 5.4 的四个错误码提供固定说明。这样，即使错误链里带有密钥或上游原文，也不会把它们写进响应和日志。其他错误继续返回通用 500。
4. `writeChatError` 用 `rand.Text()` 为这次失败生成一个编号。日志写入该编号与错误码，502 响应复用同一个编号，再附上给用户看的说明。沿用上面的示例编号，搜索 `run_id=run-failed-05` 就能找到下面这条记录。

```text
provider call failed run_id=run-failed-05 code=provider_timeout
```

再读 [TestChatHTTPProviderError](../../../apps/api/chat_http_test.go)。测试把假密钥和上游原文放进包装错误，`postFailingChat` 通过 Gin 发送 5.2 的请求，并单独捕获这次请求的日志。测试从响应中读出 `run_id` 和 `code`，逐个比对同一条日志里的两个字段，同时检查多次调用的编号没有重复。

### 实际验收

在 `apps/api` 运行。用 `newHandlerWithProvider` 注入测试实现，直接经过 Gin 路由，未启动独立服务或访问真实模型。

```sh
go test -count=1 -v -run '^TestChatHTTP' .
go test -count=1 ./...
go vet ./...
go test -race -count=1 ./...
```

| 编号 | 进程内实测 | 结论 |
| --- | --- | --- |
| A10 | 超时、无法连接、上游 HTTP 错误、响应无法解析各测直接返回与包装返回。8 次请求均为 502，每次只调用一次 `Complete`。响应只有 `code`、`message`、`run_id`。8 个编号非空且互不重复，逐次匹配日志中的编号和错误码。响应和日志均未出现假密钥或上游原文 | 通过 |

首次运行新增用例时，8 组上游错误都得到 `500 {"error":"chat failed"}`。完成错误分类后，专项、全量测试、`go vet` 和竞态检测均通过。原有行为也做了回归。

- **500**　`TestChatHTTPInternalError` 覆盖普通错误、文字中含已知错误码的普通错误和未收录的 Provider 错误码。三组都只返回 `{"error":"chat failed"}`。
- **422**　`TestChatHTTPInvalidRequest` 的六组非法输入均指出问题，调用 Provider 0 次。
- **200**　`TestChatHTTPOrder` 和 [TestGenerationForwarding](../../../apps/api/generation_test.go) 验证订单追问的成功响应仍有六个字段，带上限 128 时 Mock 用量仍为 11/25。

本步验证了 Gin 收到上游错误后怎样响应。由配置选中适配器、向本机假上游发出请求并把 429 转换为 502 的整条路径见[任务 6](#510-任务-6-启动时选择模型服务)。

## 5.10 任务 6 启动时选择模型服务

**依赖任务 1～5，验收 A11、A12。** 交付工厂函数，让服务在启动时选择 Provider，更新健康检查、说明页和回归测试。仍然只用本机假上游。

### AI 开发指令

```text
使用 $acceptance-first-dev 完成第 5 课任务 6。apps/api 已有配置读取、Mock、完整的 OpenAICompatibleProvider 和 502 处理。
按 docs/guide/01-llm-gateway/05-接入OpenAI兼容服务.md 的 5.2、5.4、5.10 列 A11、A12，先写工厂和路由测试。
在 apps/api 增加工厂，启动时注入 Provider，给 /health 增加 provider 字段，更新 /docs 和相关测试。同步根 README 的运行说明。
启动时读取一次配置，错误在监听前返回，禁止静默切回 Mock。保留测试注入能力，ChatService 和路由不按厂商分支。
无配置时 GET /health 返回 {"status":"ok","provider":"mock"}。用隔离配置、假密钥和 httptest.NewServer
切到 openai_compatible，健康检查显示该名称且上游收到 0 次请求。两套配置都走同一 POST /v1/chat。
发送 5.2 的订单追问，Mock 回显且用量 11/25，假上游收到一次 max_tokens=128，返回 5.4 的样例，
验收正文、demo-a-v2、80/24、非空 run_id 和非负 latency_ms，再验证用量缺失与零以及上游 429 转脱敏 502。
用 TestProviderFactory、TestGateway 前缀新增用例，同步 TestHealth、TestDocs，保留旧路由行为。
不读取个人配置，不调用外部模型，不增加路由。运行专项、全量测试和 go vet。
报告配置注入位置、首次失败、上游次数及实测，回填任务 6。整课的独立进程和真实调用留到 5.11。
```

### 代码讲解

想让“那订单导出会受影响吗？”得到模型的回答，客户端需要改哪个字段？先把 5.2 的请求固定下来，沿代码看哪些决定在收到请求前就已经做完了。

1. **读配置。** [main.go](../../../apps/api/main.go) 中的 `main` 先调用 `newHandler`。它读取一次 [loadSettings](../../../apps/api/config.go)，拿到本次启动使用的配置。任何一步返回错误，`main` 都会在调用 `ListenAndServe` 前退出。
2. **选实现。** [newProvider](../../../apps/api/provider_factory.go) 是工厂函数，职责是根据配置创建一个 `ModelProvider`。配置通过校验后，`mock` 使用 `MockProvider{}`，`openai_compatible` 用地址、密钥、默认模型和超时创建适配器。配置错误时不会偷偷切回 Mock。
3. **交给路由。** `newHandlerWithProvider` 接收这次选择的名称和实现。健康检查只返回名称与 `status`，聊天路由把实现交给 [ChatService](../../../apps/api/chat_service.go)。测试可以在这里注入一个会报错的实现。业务代码无需判断厂商或重新读配置。
4. **核对同一份输入。** 读 [TestGatewayMock 和 TestGatewayOpenAICompatible](../../../apps/api/gateway_test.go)。两个用例共用 `orderChatBody`。测试在创建服务后把环境变量改成另一种模式，健康检查和聊天仍沿用最初的选择。要切换服务，重启后原样重发请求即可。

为什么健康检查成功，紧接着聊天却失败？看 `rate limited` 用例。假上游准备返回 429，但请求 `/health` 时它一次都没有被调用。直到提交订单追问才真正发送请求，网关随后把 429 转为带编号的 502。

[TestDocs](../../../apps/api/main_test.go) 通过本机临时 HTTP 服务检查 [接口说明页](../../../apps/api/docs.html)。`go:embed` 在编译时把页面装进程序，运行时无需按工作目录查找 HTML 文件。页面和[根 README](../../../README.md) 都说明了如何确认当前 Provider。

### 实际验收

在 `apps/api` 运行。使用临时目录、受控环境、假密钥和本机 `httptest.NewServer`。Gin 的聊天请求走进程内路由，适配器通过 HTTP 访问本机假上游。

```sh
go test -count=1 -v -run '^Test(ProviderFactory|Gateway|Health|Docs|Routing)' .
go test -count=1 ./...
go vet ./...
go test -race -count=1 ./...
```

| 编号 | 实测 | 结论 |
| --- | --- | --- |
| A11 | 未知模式、非法超时、缺地址或密钥时，启动入口返回对应字段的错误，没有创建可用的路由。默认模式和兼容模式的健康检查都返回 200，名称分别为 `mock` 和 `openai_compatible`。启动和健康检查向假上游发出 0 次请求，每个有效的兼容模式聊天请求只发出 1 次 | 通过 |
| A12 | 本机临时服务的 `/docs` 返回 200，说明页和 README 中的试发示例均得到预期 Mock 回答。两个 HEAD 请求均返回 200、空正文。404 和 405 的响应及允许的方法符合原约定。兼容模式收到 `{}` 时返回 422，指出 `messages`，上游调用 0 次 | 通过 |

同一份订单请求的返回结果如下。成功响应都包含六个字段，`run_id` 非空，`latency_ms` 非负。

| 服务端选择或上游返回 | 客户端实测 |
| --- | --- |
| 无配置 | 200，`mock-1` 回答“Mock 回复：我收到了『那订单导出会受影响吗？』”，模拟用量 11/25 |
| 假上游返回 5.4 的固定回答 | 收到四条有序消息和 `max_tokens=128`。客户端得到 200、5.2 的完整正文、`demo-a-v2` 和用量 80/24 |
| 假上游省略用量或只提供一项 0 | 输入和输出用量分别得到 `null/null`、`0/null`、`null/0`，字段都保留 |
| 假上游返回 429 | 502，错误码 `provider_http_error`，编号与日志一致，响应和日志均不含假密钥或上游原文 |

首次在旧实现上运行新版断言，`/health` 只返回 `{"status":"ok"}`，`/docs` 缺少 Provider、生成参数和 502 的说明。实现后专项、全量测试、`go vet`、竞态检测和 20 轮乱序专项均通过。独立进程和真实模型的结果见下节。

## 5.11 整课验收

**2026-12-30 · A1～A14 通过。** 先在 `apps/api` 复测 A1～A12，再用独立的客户端向 `127.0.0.1:8000` 发请求。两次启动使用同一个 Go 程序，客户端都发送 5.2 的四条消息，省略模型名，输出上限为 128。

### A1～A12 全量回归

```sh
go test -count=1 -json ./...
go test -count=1 -cover ./...
go vet ./...
go test -race -count=1 ./...
go test -count=10 -shuffle=on ./...
```

Go 1.27.5 实测 45 个测试函数、134 个子测试全部通过，无跳过，语句覆盖率 95.6%。静态检查和竞态检测通过。另在禁止测试进程读取项目 `.env`、只允许本机出站连接的环境中完成了 10 轮乱序回归。

| 编号 | 本次复核结果 |
| --- | --- |
| [A1、A2](#55-任务-1-读取配置) | 空目录启动选中 Mock。环境变量覆盖文件，0.5 秒读成 500 毫秒。未知模式、非法超时、缺地址或密钥时进程在监听前退出，错误指出字段，假上游收到 0 次请求。Git 忽略 `.env`，已跟踪 `.env.example`。 |
| [A3、A4](#56-任务-2-传递生成参数) | 旧请求的上限为 512，主例为 128，显式温度 0 保留。19 组非法生成参数或模型名均返回 422，指出字段，Provider 调用 0 次。 |
| [A5～A7](#57-任务-3-取得完整回答) | 假上游每次只收到一个带鉴权的 POST，四条消息有序，`max_tokens=128`。用量 80/24、缺失和 0 均正确返回。预取消没有请求，连接失败、超时、429 和坏响应均按约定分类。 |
| [A8、A9](#58-任务-4-逐段读取回答) | 假上游发第二段前，第一段已经交付。读到 `[DONE]` 就返回。取消或回调报错后停止交付并关闭响应体。 |
| [A10](#59-任务-5-把上游失败告诉调用方) | 独立进程分别遇到连接拒绝、0.5 秒超时、429 和坏 JSON，均返回 502。四次的错误码和编号逐条匹配日志，响应和日志均不含假密钥或上游原文。普通内部错误在 Gin 测试中仍为 500。 |
| [A11、A12](#510-任务-6-启动时选择模型服务) | 启动、健康检查和非法输入均未触发假上游，合法聊天每次只发一个请求。独立进程复核了两条 HEAD 的空响应、5 个 404 和 3 个 405，允许的方法均正确。 |

### A13 用 Mock 跑通同一条追问

终端 A 从项目根目录启动。显式指定 `mock`，避免被本机文件中的真实模式覆盖。

```sh
cd apps/api
MODEL_PROVIDER=mock go run .
```

终端 B 在任意目录执行。将 5.2 的输入保存在当前终端变量里，稍后切换 Provider 时复用。

```sh
base=http://127.0.0.1:8000
question='{
  "messages": [
    {"role": "system", "content": "只依据原文作答，缺少的信息请明确说明。"},
    {"role": "user", "content": "订单接口将在下月移除 buyer_name 字段。请用一句话概括变更，并说明影响哪些调用方。"},
    {"role": "assistant", "content": "订单接口下月将移除 buyer_name 字段，公告未列出受影响的调用方。"},
    {"role": "user", "content": "那订单导出会受影响吗？"}
  ],
  "generation": {"max_output_tokens": 128}
}'

curl -i "$base/health"
curl -i "$base/docs"
curl -i "$base/v1/chat" -H 'Content-Type: application/json' --data-binary "$question"
curl -i "$base/v1/chat" -H 'Content-Type: application/json' -d '{}'
```

依次核对 `provider`、说明页、完整回答和错误字段。最后回终端 A 按 Ctrl+C 停止服务。保留终端 B。

### A14 切换到真实模型

这一步会把示例对话发送给配置的服务，可能消耗额度。没有可用密钥时，保留「真实调用未验证」，可以继续用 Mock 练习。

1. 确认 A1 已通过。在 `apps/api` 使用本机编辑器填写被忽略的 `.env`。文件不存在时才从 `.env.example` 复制。不要把真实密钥放进 AI 指令、命令历史、日志、截图或提交。
2. 选择支持本课 Chat Completions 字段的模型。设置 `MODEL_PROVIDER=openai_compatible`、`MODEL_BASE_URL`、`MODEL_API_KEY`、`MODEL_NAME` 和 `MODEL_TIMEOUT_SECONDS=30`。基础地址按所用服务填写。5.4 的示例域名和模型名称仅供测试。
3. 在终端 A 的 `apps/api` 用下面的命令启动。括号让这次启动忽略当前终端里可能已有的五个同名变量，避免旧地址或旧密钥覆盖刚填写的文件。原终端的环境保持不变。

```sh
(
  unset MODEL_PROVIDER MODEL_BASE_URL MODEL_API_KEY MODEL_NAME MODEL_TIMEOUT_SECONDS
  go run .
)
```

在终端 B 先执行下面第一条，确认 `provider` 已变为 `openai_compatible`，再执行第二条。复用同一个 `question`，客户端不传厂商密钥。

```sh
curl -i "$base/health"
curl -i "$base/v1/chat" -H 'Content-Type: application/json' --data-binary "$question"
```

若仍显示 `mock`，先检查是否重启了正确的进程，以及当前目录是否能加载刚才的文件。若聊天返回 502，按 `run_id` 查日志。先看状态码和错误类别，再核对基础地址是否重复了 `/v1`、密钥是否有效、模型是否支持这些参数，以及返回格式是否符合 5.4。不要把请求头或上游原文贴进笔记。

完成后停止本次服务。下次只做本地练习时，用 `MODEL_PROVIDER=mock go run .` 显式启动。

### 独立进程实测

本次在 `apps/api` 用 `go build` 将程序编译到临时目录，仍以 `apps/api` 为工作目录，分别启动 Mock 和兼容模式。上面的 `go run .` 可复现相同的启动过程。本机 Magpie 已配置模型授权，兼容模式通过它调用 `codex/gpt-6.3-astra`。两次聊天均返回六个字段，`run_id` 非空且不同。测试结束后已停止本次启动的 API 进程。

| 编号 | 验证层次 | 预期 | 实测 |
| --- | --- | --- | --- |
| A12 | 本机说明页 | 健康检查、生成参数和错误说明与接口一致 | 通过。`/docs` 返回 200，页面和 README 的试发请求均回显“再见”，模拟用量 2/16。 |
| A13 | 本机 HTTP + Mock | 健康检查显示 `mock`，主例回显最后一句，缺消息报错 | 通过。`/health` 和聊天均为 200。`mock-1` 回复“Mock 回复：我收到了『那订单导出会受影响吗？』”，模拟用量 11/25，耗时 0 毫秒。去掉 `generation` 后回显不变。 |
| A14 | 本机 HTTP + Magpie | 健康检查显示 `openai_compatible`，同一请求得到模型的完整回答 | 通过。`/health` 和聊天均为 200。模型为 `codex/gpt-6.3-astra`，上游报告输入 3651、输出 25 个 Token，耗时 4788 毫秒。两种模式下提交 `{}` 均返回 422 并指出 `messages`。 |

收到“那订单导出会受影响吗？”这句追问后，真实模型给出了下面的回答。

> 原文未说明订单导出是否依赖 buyer_name 字段，因此无法确定是否受影响。

公告只说会移除字段，没有列出使用它的调用方。要判断实际影响，还需查订单导出是否读取该字段。

**为什么输入有 3651 个 Token？** 第一次完整调用在 Magpie 的用量记录中有 323 个未缓存输入和 3328 个缓存读取，合计 3651。128 是输出上限，这次输出了 25 个 Token。

用提交 `95fb5a3` 对应的 `apps/api` 重新构建并复测，Mock 结果不变，真实聊天再次返回 200，输入 3651、输出 26 个 Token，耗时 4554 毫秒。第二次回答多了一个“会”字，判断仍是“无法确定”。验收时核对响应字段和判断依据即可，无需逐字匹配第一次回答。

**补充验证流式读取。** 在临时 Go 测试中用 `loadSettings` 和 `newProvider` 创建同一实现，把 5.2 的请求传给 [`Stream`](../../../apps/api/openai_stream.go)，在回调里按顺序拼接文本并记录时间。仅发出一次 `stream=true` 的请求，收到 `text/event-stream` 和 `[DONE]`。首段在 3949 毫秒到达，共回调 21 次，3954 毫秒结束。拼接后仍说明无法确定影响。这里验证到 Go 的回调，对外的 `POST /v1/chat` 仍一次返回完整 JSON。

## 5.12 学习总结

再回答开头的问题。HTTP 200 只能说明网关返回了成功响应。要确认上限 128 送到了模型服务，先看 A3 中聊天服务传给 Provider 的值，再看 A5 中假上游实际收到的 `max_tokens`。如果前者是 128，后者是 512，就能把问题缩小到适配器的请求构造。真实账号和所选模型能否接受这份请求，要看 A14。

完成练习后，试着不用看代码回答三个问题。

1. 为什么 `/health` 显示 `openai_compatible`，聊天仍可能失败？[对照任务 6](#510-任务-6-启动时选择模型服务)
2. 为什么 `choices: []` 在一次完整回答和流式统计事件中有不同的处理？[对照任务 3](#57-任务-3-取得完整回答) 和 [任务 4](#58-任务-4-逐段读取回答)
3. 为什么收到两段文字后还要检查回调时机和结束标记？[对照任务 4](#58-任务-4-逐段读取回答)

**本课结论**　健康检查说明启动时选中了哪个 Provider。假上游能核对每一条消息和参数，也能稳定重现故障。真实调用验证了当前配置下的模型能接受这份请求，返回完整回答和流式片段。三种检查回答的是不同的问题。

这次每个客户端还要自己写“只依据原文作答”这条规则。如果订单公告摘要有三个入口，改一次规则就得检查三个地方。[第 6 课](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-06-prompt-management.html)会把这些提示词整理成带变量和版本的模板。
