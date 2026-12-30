# 学习目录与进度

跟随 [AI Agent 101](https://agent101.riconext.cn/course/) 的七章课程，在同一个项目中逐步实现 Agent 平台。后端用 Go 实践，每课保留原课程的学习目标和验收要求。

**从这里继续**　[第 1 章第 6 课 · 管理提示词模板、变量与版本](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-06-prompt-management.html)。

**上一课已完成**　[第 5 课整课验收](01-llm-gateway/05-接入OpenAI兼容服务.md#511-整课验收) A1～A14 全部通过。同一份订单追问已验证 Mock、假上游和 Magpie 真实模型，另已验证 Go 端的流式回调。

## 学习路线

| 章 | 原课程 | 本章要解决的问题 |
| --- | --- | --- |
| 01 | [LLM Gateway](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/) | 如何统一调用模型、追踪成本并中止生成？ |
| 02 | [Tool Runtime 与 MCP](https://agent101.riconext.cn/course/core/chapter-02-tool-runtime-mcp/) | 如何让模型在权限范围内调用工具？ |
| 03 | [Agent Loop 与 Codebase Agent](https://agent101.riconext.cn/course/core/chapter-03-agent-loop-codebase-agent/) | 如何让 Agent 分步修改代码、验证结果并及时停止？ |
| 04 | [Context、Memory 与 RAG](https://agent101.riconext.cn/course/core/chapter-04-context-memory-codebase-rag/) | 如何为当前任务选出需要的上下文和历史信息？ |
| 05 | [Multi-Agent 与 Skill](https://agent101.riconext.cn/course/core/chapter-05-multi-agent-skills/) | 如何分配任务、复用技能并合并多个 Agent 的结果？ |
| 06 | [Agent Eval](https://agent101.riconext.cn/course/core/chapter-06-agent-eval/) | 如何用可重复的评测判断改动有没有效果？ |
| 07 | [生产工程与治理](https://agent101.riconext.cn/course/core/chapter-07-production-governance/) | 如何部署平台、控制成本并管理运行风险？ |

## 第一章 · LLM Gateway

点击课题可阅读原讲义，点击右侧笔记可查看我们的实践。进度按本项目的验收结果更新。

| 课次 | 课题 | 进度与笔记 |
| --- | --- | --- |
| 01 | [认识 Agent 工程与课程平台](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-01-agent-engineering-map.html) | [已完成 · 书面自检](01-llm-gateway/01-认识Agent工程.md) |
| 02 | [建立可测试的后端](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-02-testable-backend.html) | [已完成 · 学习笔记](01-llm-gateway/02-建立可测试的后端.md) |
| 03 | [理解 LLM API 与模型调用边界](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-03-llm-api-model-boundaries.html) | [已完成 · 书面自检](01-llm-gateway/03-从一次模型调用到模型网关的设计.md) |
| 04 | [用 Provider 隔离模型服务，接入 Mock](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-04-provider-abstraction-mock.html) | [已完成 · 进程内与本机 HTTP 验收通过](01-llm-gateway/04-用Provider隔离模型服务.md) |
| 05 | [接入 OpenAI 兼容服务](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-05-openai-compatible-provider.html) | [已完成 · 独立进程与真实模型联调通过](01-llm-gateway/05-接入OpenAI兼容服务.md) |
| 06 | [管理提示词模板、变量与版本](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-06-prompt-management.html) | 未开始 |
| 07 | [定义结构化输出契约](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-07-structured-output-contract.html) | 未开始 |
| 08 | [处理输出失败与 Schema 变更](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-08-structured-output-recovery.html) | 未开始 |
| 09 | [重试、降级与模型路由](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-09-reliability-routing.html) | 未开始 |
| 10 | [追踪每次调用的耗时和成本](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-10-observability-cost.html) | 未开始 |
| 11 | [实现可取消的 SSE 流式接口](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-11-sse-streaming.html) | 未开始 |
| 12 | [搭建网关控制台](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-12-gateway-console.html) | 未开始 |
| 13 | [设计网关验收任务](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-13-gateway-acceptance-tasks.html) | 未开始 |
| 14 | [运行基线任务并生成报告](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-14-baseline-runner-report.html) | 未开始 |
| 15 | [完成 M1 联调验收与复盘](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-15-m1-integration-acceptance.html) | 未开始 |

本章最后用[第一章验收标准](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/)逐项核对网关行为，把实测结果和遗留问题写入[开发日志](../dev-log.md)。
