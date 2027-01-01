# 在 VS Code 里双向查看 Go 接口和实现

**优先试 [GoGo CodeLens](https://marketplace.visualstudio.com/items?itemName=xiaoxuxxxx.gogo-codelens)**。它在接口、结构体和双方的方法声明上方显示可点击的小字，这种提示叫 CodeLens。点向下箭头看有哪些实现，点向上箭头回到接口。一个方法对应多个接口时，可以在原文件里预览所有候选。作者的截图展示了[接口上方的实现数](https://github.com/XiaoXuxxxx/gogo-codelens/blob/dd3ff2f27df047d8ac458b2b083f4e10c22a6f42/docs/images/interface_everything.png)和[具体方法上方的接口数](https://github.com/XiaoXuxxxx/gogo-codelens/blob/dd3ff2f27df047d8ac458b2b083f4e10c22a6f42/docs/images/method_all.png)。

## 先用项目里的代码试一次

只装[官方 Go 扩展](https://marketplace.visualstudio.com/items?itemName=golang.go)也能双向查。把光标放在**类型名或方法名**上，macOS 用 `⌘F12` 转到实现，`⌘⇧F12` 在原处预览。Windows 和 Linux 把 `⌘` 换成 `Ctrl`。[VS Code 默认键位](https://github.com/microsoft/vscode/blob/main/src/vs/editor/contrib/gotoSymbol/browser/goToCommands.ts#L530-L589) · [gopls 查询规则](https://go.dev/gopls/features/navigation#implementation)

例如在 [s.provider.Complete](../../apps/api/chat_service.go#L21) 上按 `F12` 会看到接口怎么声明这个方法。想直接读具体代码，就把光标放在 `Complete` 上按 `⌘⇧F12`。要把类型关系留在侧栏里，可在类型名上执行 [Show Type Hierarchy](https://go.dev/gopls/features/navigation#type-hierarchy)，用 Show Subtypes 看实现，用 Show Supertypes 看接口。

## 本机实际查询结果

2026-12-30 在 macOS 上核对了 VS Code 1.151.1、官方 Go 扩展 0.60.0 和扩展日志使用的 `gopls` 0.24.0。以下结果来自独立启动的同一版本语言服务器，直接查询了工作区的 Go 源码。

| 光标位置 | gopls 返回的结果 |
| --- | --- |
| [ModelProvider](../../apps/api/provider.go#L18) | 4 个实现，含 [MockProvider](../../apps/api/mock_provider.go#L13)、[*OpenAICompatibleProvider](../../apps/api/openai_compatible.go#L17) 和两个测试类型 |
| 两个非测试结构体的类型名 | 各自反查到 [ModelProvider](../../apps/api/provider.go#L18) |
| [ModelProvider.Complete](../../apps/api/provider.go#L21) 和 [Complete 调用处](../../apps/api/chat_service.go#L21) | 都返回 4 个方法实现。[Mock 的 Complete](../../apps/api/mock_provider.go#L16) 和 [OpenAI 兼容服务的 Complete](../../apps/api/openai_compatible.go#L107) 都能反查到接口方法 |
| [ModelProvider.Stream](../../apps/api/provider.go#L26) | 返回 4 个方法实现。[Mock 的 Stream](../../apps/api/mock_provider.go#L63) 和 [OpenAI 兼容服务的 Stream](../../apps/api/openai_compatible.go#L125) 都能反查到接口方法 |

类型层次查询也返回相同的 4 个类型，其中 [exampleProvider](../../apps/api/provider_test.go#L12) 和 [recordingChatProvider](../../apps/api/chat_service_test.go#L14) 只出现在测试文件里。数量表示满足接口的候选。判断服务实际使用哪个实现，要看[启动时传给处理器的对象](../../apps/api/main.go#L28)，调研时这里传的是 `MockProvider{}`。

另外在独立语言服务器的内存里临时增加一个只声明 `Stream` 的接口，再从 `(*OpenAICompatibleProvider).Stream` 反查，返回了两个接口方法。这个例子没有写入项目文件。下表里前两款插件处理这种情况的方式不同。

## 三款插件怎么选

下表依据 2026-12-30 查阅的扩展市场说明和对应版本源码。[GoGo CodeLens](https://github.com/XiaoXuxxxx/gogo-codelens/blob/dd3ff2f27df047d8ac458b2b083f4e10c22a6f42/src/vscode/VsCodeWrapper.ts#L21-L34)、[Go Implementation Lens](https://github.com/anirudhagarwal365/go-implementation-lens/blob/f9f925b322baeeba59ce922db51ff72357ca2f7d/src/goAnalyzer.ts#L155-L167) 和 [Go Interface Detector](https://github.com/rifanid98/vs-go-interface-detector/blob/a058100cd3508250587dbbc8905f0c11bd44ec9a/src/extension.ts#L108-L151) 都调用 VS Code 的实现查询，Go 项目通常由 `gopls` 提供结果。若「转到实现」本身查不到，先检查 Go 语言服务和模块加载情况。[gopls 官方 CodeLens 列表](https://go.dev/gopls/codelenses) 暂未列出接口实现计数。

| 插件和扩展 ID | 类型和方法提示 | 点击后与使用限制 |
| --- | --- | --- |
| [GoGo CodeLens](https://marketplace.visualstudio.com/items?itemName=xiaoxuxxxx.gogo-codelens) 1.4.4 <br> `xiaoxuxxxx.gogo-codelens` | 类型、方法均可双向查看。声明上方用 ↓↓ 和 ↑↑ 标明方向，多项显示数量 | [一个结果直达，多个结果在原处预览](https://github.com/XiaoXuxxxx/gogo-codelens/blob/dd3ff2f27df047d8ac458b2b083f4e10c22a6f42/src/codelens/CodeLensMaker.ts#L44-L66)。默认反查提示不写接口名。[方法定位代码](https://github.com/XiaoXuxxxx/gogo-codelens/blob/dd3ff2f27df047d8ac458b2b083f4e10c22a6f42/src/symbol/handler/MethodSymbolHandler.ts#L94-L144) 可能漏掉整段写在一行的方法 |
| [Go Implementation Lens](https://marketplace.visualstudio.com/items?itemName=AnirudhAgarwal.go-implementation-lens) 1.1.0 <br> `AnirudhAgarwal.go-implementation-lens` | 类型、方法均有[行号旁箭头](https://github.com/anirudhagarwal365/go-implementation-lens/blob/f9f925b322baeeba59ce922db51ff72357ca2f7d/src/gutterDecorationProvider.ts#L38-L90)。点声明上方的文字跳转，反查能直接看到[接口名或接口方法名](https://github.com/anirudhagarwal365/go-implementation-lens/blob/f9f925b322baeeba59ce922db51ff72357ca2f7d/src/codeLensProvider.ts#L132-L189) | 正向多结果默认进侧栏。结构体可列多个接口，但[从具体方法反查只取第一个结果](https://github.com/anirudhagarwal365/go-implementation-lens/blob/f9f925b322baeeba59ce922db51ff72357ca2f7d/src/goAnalyzer.ts#L230-L251)，要看全可按 `⌘F12` |
| [Go Interface Detector](https://marketplace.visualstudio.com/items?itemName=rifanid98.go-interface-detector) 0.1.2 <br> `rifanid98.go-interface-detector` | 提供方法级双向链接、左侧绿勾和[悬停提示](https://github.com/rifanid98/vs-go-interface-detector/blob/a058100cd3508250587dbbc8905f0c11bd44ec9a/src/extension.ts#L430-L499)，未提供类型声明上的双向链接 | 多结果可在原处预览或用下拉列表。它用[正则识别接收者](https://github.com/rifanid98/vs-go-interface-detector/blob/a058100cd3508250587dbbc8905f0c11bd44ec9a/src/extension.ts#L366-L395)，本项目的 [func (MockProvider) Complete](../../apps/api/mock_provider.go#L16) 没写接收者变量名，反查提示会漏掉 |

## 建议配置

三款扩展中一次只启用一款，避免提示重叠。按 `⌘⇧X` 在扩展面板中搜索 `@id:xiaoxuxxxx.gogo-codelens`。若只关心接口关系，关闭 GoGo CodeLens 的[引用计数](https://github.com/XiaoXuxxxx/gogo-codelens/blob/dd3ff2f27df047d8ac458b2b083f4e10c22a6f42/package.json#L59-L68)即可。以下是可合并到现有 `settings.json` 的示例，保留前两项就能使用默认英文提示，其余项是可选的[中文显示模板](https://github.com/XiaoXuxxxx/gogo-codelens/blob/dd3ff2f27df047d8ac458b2b083f4e10c22a6f42/package.json#L111-L253)。

```json
{
  "editor.codeLens": true,
  "gogoCodeLens.codelens.enabled.showReferences": false,
  "gogoCodeLens.codelens.interface.implementBy.singularTemplate": "↓ 1 个实现",
  "gogoCodeLens.codelens.interface.implementBy.pluralTemplate": "↓ {{ count }} 个实现",
  "gogoCodeLens.codelens.childMethodInterface.implementBy.singularTemplate": "↓ 1 个实现",
  "gogoCodeLens.codelens.childMethodInterface.implementBy.pluralTemplate": "↓ {{ count }} 个实现",
  "gogoCodeLens.codelens.childMethodInterface.implementBy.emptyText": "暂无实现",
  "gogoCodeLens.codelens.struct.implementFrom.singularTemplate": "↑ 查看接口",
  "gogoCodeLens.codelens.struct.implementFrom.pluralTemplate": "↑ {{ count }} 个接口",
  "gogoCodeLens.codelens.method.implementFrom.singularTemplate": "↑ 查看接口方法",
  "gogoCodeLens.codelens.method.implementFrom.pluralTemplate": "↑ {{ count }} 个接口方法"
}
```

按上面的模板和本次查询结果，预计 `ModelProvider.Stream` 上方显示「↓ 4 个实现」，`(*OpenAICompatibleProvider).Stream` 上方显示「↑ 查看接口方法」。这些文字只在编辑器中展示。

**验证范围**　已实测语言服务的双向查询和类型层次。单独用 Go Interface Detector 的接收者正则检查项目中 8 个 `Complete` 和 `Stream` 实现声明，匹配 4 个，漏掉 4 个未命名接收者。未安装第三方扩展或改动设置，三款插件的界面、点击效果和性能均未在 VS Code 中实测。
