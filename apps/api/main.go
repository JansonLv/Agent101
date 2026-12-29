package main

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	healthPath     = "/health"
	healthResponse = `{"status":"ok"}`
	chatPath       = "/v1/chat"
)

func main() {
	server := &http.Server{
		Addr:              "127.0.0.1:8000",
		Handler:           newHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Agent Platform API: http://%s/docs", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func newHandler() http.Handler {
	return newHandlerWithProvider(MockProvider{})
}

func newHandlerWithProvider(provider ModelProvider) http.Handler {
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.RedirectTrailingSlash = false

	// 沿用 net/http 的 404 和 405 响应格式。
	router.NoRoute(gin.WrapF(http.NotFound))
	router.NoMethod(func(c *gin.Context) {
		http.Error(c.Writer, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
	})

	router.GET(healthPath, health)
	router.HEAD(healthPath, health)
	router.GET("/docs", docs)
	router.HEAD("/docs", docs)
	router.POST(chatPath, chatHandler(NewChatService(provider)))
	return router
}

func health(c *gin.Context) {
	c.Data(http.StatusOK, "application/json", []byte(healthResponse))
}

func docs(c *gin.Context) {
	const page = `<!doctype html>
<html lang="zh-CN">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Agent Platform API</title>
<style>
body { max-width: 52rem; margin: 2rem auto; padding: 0 1rem; font: 1rem/1.6 system-ui, sans-serif; color: #19283b; }
pre { padding: 1rem; background: #f2f5f8; overflow: auto; border-radius: .4rem; }
small { font-size: .6em; color: #52667c; }
</style>
<h1>Agent Platform API <small>0.1.0</small></h1>
<h2><a href="` + healthPath + `">GET ` + healthPath + `</a></h2>
<p>检查 HTTP 服务能否响应请求。此接口不会调用模型或检查外部依赖。</p>
<pre>200 OK
Content-Type: application/json

` + healthResponse + `</pre>
<h2>POST ` + chatPath + `</h2>
<p>本地 Mock 无需密钥，按顺序传入至少一条消息。它会回显最后一条 user 消息，返回完整 JSON。</p>
<p>role 可为 system、user 或 assistant，content 至少一个字符。model 可省略，默认使用 mock-1。</p>
<h3>试发两条消息</h3>
<pre>curl -i http://127.0.0.1:8000` + chatPath + ` \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"你好"},{"role":"user","content":"再见"}]}'</pre>
<h3>200 · 响应示例</h3>
<pre>{
  "run_id": "run-demo-01",
  "text": "Mock 回复：我收到了『再见』",
  "model": "mock-1",
  "input_tokens": 2,
  "output_tokens": 16,
  "latency_ms": 0
}</pre>
<p>每次调用都会生成新的 run_id 并记录耗时。Mock 用字符数模拟用量。</p>
<h3>422 · 请求校验失败</h3>
<p>例如提交 {} 时没有提供 messages，服务会在调用 Mock 前返回错误。</p>
<pre>{"error":"messages must contain at least one message"}</pre>
</html>`
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(page))
}
