# agent101

我们跟随 [AI Agent 101](https://agent101.riconext.cn/course/) 课程，从搭建模型网关开始，一步步写出自己的 Agent。

[学习目录与进度](docs/guide/README.md) · [开发日志](docs/dev-log.md) · [协作约定](AGENTS.md)

## 在浏览器里读笔记

在项目根目录运行 `./tools/docs/serve`，打开[本地学习目录](http://127.0.0.1:4317/)。已用 Hugo 0.173.2 验证。macOS 可用 `brew install hugo` 安装，已安装旧版时用 `brew upgrade hugo` 升级。

保存 `docs/` 下的 Markdown 后，浏览器会自动刷新。笔记中的源码链接用本机 VS Code 打开。阅读服务独立于网关，只监听本机，按 Ctrl+C 停止。

## 运行 HTTP 服务

服务使用 Go 1.27.5 和 Gin v1.13.0。使用 asdf 时，可以在项目根目录运行 `asdf install golang`，安装 [.tool-versions](.tool-versions) 指定的 Go 版本。其他安装方式只需满足 [go.mod](apps/api/go.mod) 的 Go 版本要求。

从项目根目录启动。首次运行会下载依赖。下面的命令为本次启动指定本机 Mock，无需模型密钥。没有配置时也默认使用 Mock。

```sh
cd apps/api
go test ./...
MODEL_PROVIDER=mock go run .
```

在另一个终端先确认当前 Provider 为 `mock`，再试发消息和摘要原文。

```sh
curl -i http://127.0.0.1:8000/health
curl -i http://127.0.0.1:8000/v1/chat \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"再见"}],"generation":{"max_output_tokens":128}}'
curl -i http://127.0.0.1:8000/v1/summaries \
  -H 'Content-Type: application/json' \
  -d '{"text":"结构化输出必须先经过 JSON 解析和业务 Schema 校验，才能进入后续业务流程。"}'
```

健康检查应返回 HTTP 200 和 `{"status":"ok","provider":"mock"}`。聊天响应的 `text` 应为“Mock 回复：我收到了『再见』”，`model` 为 `mock-1`。摘要响应的 `schema_version` 应为 `summary.v1`，可直接读到 `result.keywords` 数组 `["mock","summary"]`。在浏览器打开[接口说明](http://127.0.0.1:8000/docs)可查看完整示例。按 Ctrl+C 停止服务。

### 切换到 OpenAI 兼容服务

服务启动时只读一次配置。进程环境变量优先于工作目录的可选 `.env`，未设置的项使用默认值。配置有误时服务在监听前退出。

1. 在 `apps/api` 中参考 [`.env.example`](apps/api/.env.example) 编辑本机 `.env`。仅在文件不存在时从模板复制。不要提交密钥。
2. 设置 `MODEL_PROVIDER=openai_compatible`、`MODEL_BASE_URL`、`MODEL_API_KEY` 和可用的 `MODEL_NAME`。基础地址按服务要求包含版本路径，例如 `https://models.example.com/v1`，适配器会追加 `/chat/completions`。`MODEL_TIMEOUT_SECONDS` 默认 30，允许正小数。
3. 在 `apps/api` 运行 `go run .`，先检查 `/health` 中的 `provider` 是否为 `openai_compatible`。健康检查不会调用上游。确认后再发聊天请求，这会向配置的服务发送对话，可能产生费用。

上游调用失败时，客户端会收到 HTTP 502，可用响应中的 `run_id` 查找同一次失败的日志。详细操作和验证范围见[第 5 课](docs/guide/01-llm-gateway/05-接入OpenAI兼容服务.md#510-整课验收)。

## 目录结构

```text
agent101/
├── AGENTS.md             # 课程、开发与文档记录约定
├── apps/                 # 应用与服务
│   ├── api/              # 网关、工具调用、Agent 与评测接口
│   ├── web/              # 对话、任务、审批与运营控制台
│   └── worker/           # 预留给后续执行长任务的独立进程
├── packages/             # 评测资源与共享协议
│   ├── evals/            # 标准任务集（Golden Tasks）、基准测试与评测结果
│   └── shared/           # 跨应用共享协议
├── infra/                # 数据库、缓存和部署配置
└── docs/                 # 学习文档、架构设计、基线、运维手册与复盘记录
    ├── dev-log.md        # 开发过程、关键决策、验证结果与复盘
    └── guide/            # 我们的学习文档，记录我们如何一步步写出 Agent
        ├── README.md     # 课程目录与学习进度
        └── 01-llm-gateway/  # 第一章学习笔记
```
