# 学习目录与进度

跟随 [AI Agent 101](https://agent101.riconext.cn/course/) 的七章课程，在同一个项目中逐步实现 Agent 平台。后端用 Go 实践，每课保留原课程的学习目标和验收要求。

**从这里继续**　[第 8 课](01-llm-gateway/08-处理输出失败与Schema变更.md)讲义已准备，实践未验证。先对照[两份模型答复](01-llm-gateway/08-处理输出失败与Schema变更.md#81-前言)，判断第一次错在哪里，再看[错误分类](01-llm-gateway/08-处理输出失败与Schema变更.md#82-为失败建立稳定分类)和[有限纠错](01-llm-gateway/08-处理输出失败与Schema变更.md#84-实现有限纠错)。从[指令 1](01-llm-gateway/08-处理输出失败与Schema变更.md#ai-指令-1-处理摘要失败)开始实践。

**复习第 7 课**　从[真实模型联调](01-llm-gateway/07-定义结构化输出契约.md#真实模型联调)查看网关发出的请求和模型返回的摘要，核对同一笔 Token 用量。[第六步](01-llm-gateway/07-定义结构化输出契约.md#77-第六步用样本核对两份约束)可查看导出的 JSON Schema，用[指令 3](01-llm-gateway/07-定义结构化输出契约.md#ai-指令-3-导出-json-schema)复测。

**复习第 6 课**　对照[两条消息](01-llm-gateway/06-管理提示词模板、变量与版本.md#63-system-prompt-的职责边界)和[模板](01-llm-gateway/06-管理提示词模板、变量与版本.md#64-创建-prompt-数据模型)，看看换一篇原文时什么会变。首次开发可复制[一条 AI 指令](01-llm-gateway/06-管理提示词模板、变量与版本.md#ai-开发与验收指令)，已有实现直接看[三项验收和七项自检](01-llm-gateway/06-管理提示词模板、变量与版本.md#611-本课验收)。

**复习前几课**　[第 1 课](01-llm-gateway/01-认识Agent工程.md#11-agent-是什么)用“要不要打开笔记”区分工作流和 Agent。[第 2 课](01-llm-gateway/02-建立可测试的后端.md#代码讲解)先看健康检查的路由和测试，再用[一条 AI 指令](01-llm-gateway/02-建立可测试的后端.md#ai-开发与验收指令)开发和[验收](01-llm-gateway/02-建立可测试的后端.md#整课验收)。[第 3 课](01-llm-gateway/03-从一次模型调用到模型网关的设计.md#32-把模型调用看成一份协议)用第 2 课笔记演示一次摘要请求，再用[五道题](01-llm-gateway/03-从一次模型调用到模型网关的设计.md#38-课堂练习)检查理解。

[第 4 课](01-llm-gateway/04-用Provider隔离模型服务.md#45-一条消息和一次请求有什么区别)先看 Mock 如何生成回复，再用[一条 AI 指令](01-llm-gateway/04-用Provider隔离模型服务.md#49-ai-开发与验收指令)接通聊天接口，[发送“你好”](01-llm-gateway/04-用Provider隔离模型服务.md#410-整课验收)检查回复。[第 5 课](01-llm-gateway/05-接入OpenAI兼容服务.md#55-启动时怎样选择-provider)讲解如何切换模型服务。[接入兼容服务](01-llm-gateway/05-接入OpenAI兼容服务.md#59-ai-开发与验收指令)后，[用一条命令](01-llm-gateway/05-接入OpenAI兼容服务.md#510-整课验收)对比两种模式如何回答“请用一句话介绍自己”，无需密钥。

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

## 基础知识专栏

[原课专栏](https://agent101.riconext.cn/foundations/)供随课查阅，不另占课次。

- [同一个模型，为什么有多种 API？](https://agent101.riconext.cn/foundations/ai-protocols)　读第 3、5 课时，可以对照模型 API、连接工具的 MCP 和用于智能体协作的 A2A。
- [项目中的 Python 知识](https://agent101.riconext.cn/foundations/python-in-project)　对照原课的 Python 示例时，查环境、类型和异步调用。Go 里的处理方式见[第 2 课的 Go 依赖与路由](01-llm-gateway/02-建立可测试的后端.md#代码讲解)和[第 4 课的流式输出](01-llm-gateway/04-用Provider隔离模型服务.md#流式输出一定要用异步吗)。

## 第一章 · LLM Gateway

点击课题可阅读原讲义，点击右侧笔记可查看我们的实践。进度按本项目的验收结果更新。

| 课次 | 课题 | 进度与笔记 |
| --- | --- | --- |
| 01 | [认识 Agent 工程与课程平台](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-01-agent-engineering-map.html) | [已完成 · 书面自检](01-llm-gateway/01-认识Agent工程.md) |
| 02 | [建立可测试的后端](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-02-testable-backend.html) | [已完成 · 健康检查与自动化测试通过](01-llm-gateway/02-建立可测试的后端.md) |
| 03 | [理解 LLM API 与模型调用边界](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-03-llm-api-model-boundaries.html) | [已完成 · 书面自检，能力矩阵为示例](01-llm-gateway/03-从一次模型调用到模型网关的设计.md) |
| 04 | [用 Provider 隔离模型服务，接入 Mock](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-04-provider-abstraction-mock.html) | [已完成 · 进程内与本机 HTTP 验收通过](01-llm-gateway/04-用Provider隔离模型服务.md) |
| 05 | [接入 OpenAI 兼容服务](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-05-openai-compatible-provider.html) | [已完成 · 独立进程与真实模型联调通过](01-llm-gateway/05-接入OpenAI兼容服务.md) |
| 06 | [管理提示词模板、变量与版本](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-06-prompt-management.html) | [已完成 · 进程内校验、渲染、版本查找和书面自检通过](01-llm-gateway/06-管理提示词模板、变量与版本.md) |
| 07 | [定义结构化输出契约](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-07-structured-output-contract.html) | [已完成 · 六步本地实践和真实模型摘要联调通过](01-llm-gateway/07-定义结构化输出契约.md) |
| 08 | [处理输出失败与 Schema 变更](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-08-structured-output-recovery.html) | [进行中 · 讲义已准备，实践未验证](01-llm-gateway/08-处理输出失败与Schema变更.md) |
| 09 | [重试、降级与模型路由](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-09-reliability-routing.html) | 未开始 |
| 10 | [追踪每次调用的耗时和成本](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-10-observability-cost.html) | 未开始 |
| 11 | [实现可取消的 SSE 流式接口](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-11-sse-streaming.html) | 未开始 |
| 12 | [搭建网关控制台](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-12-gateway-console.html) | 未开始 |
| 13 | [设计网关验收任务](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-13-gateway-acceptance-tasks.html) | 未开始 |
| 14 | [运行基线任务并生成报告](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-14-baseline-runner-report.html) | 未开始 |
| 15 | [完成 M1 联调验收与复盘](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/lesson-15-m1-integration-acceptance.html) | 未开始 |

本章最后用[第一章验收标准](https://agent101.riconext.cn/course/core/chapter-01-llm-gateway/)逐项核对网关行为，把实测结果和遗留问题写入[开发日志](../dev-log.md)。
