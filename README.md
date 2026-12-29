# agent101

我们跟随 [AI Agent 101](https://agent101.riconext.cn/course/) 课程，从搭建模型网关开始，一步步写出自己的 Agent。

[学习目录与进度](docs/guide/README.md) · [开发日志](docs/dev-log.md) · [协作约定](AGENTS.md)

## 运行 HTTP 服务

服务使用 Go 1.27.5 和 Gin v1.13.0。使用 asdf 时，可以在项目根目录运行 `asdf install golang`，安装 [.tool-versions](.tool-versions) 指定的 Go 版本。其他安装方式只需满足 [go.mod](apps/api/go.mod) 的 Go 版本要求。

从项目根目录执行下面的命令。首次运行会下载依赖，无需配置模型密钥。

```sh
cd apps/api
go test ./...
go run .
```

在另一个终端执行 `curl -i http://127.0.0.1:8000/health`，应收到 HTTP 200 和 `{"status":"ok"}`。这只检查本机 HTTP 服务能否响应。浏览器可打开[接口说明](http://127.0.0.1:8000/docs)，在启动服务的终端按 Ctrl+C 停止。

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
