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
<h1>Agent Platform API <small>0.1.0</small></h1>
<h2><a href="` + healthPath + `">GET ` + healthPath + `</a></h2>
<p>检查 HTTP 服务能否响应请求。此接口不会调用模型或检查外部依赖。</p>
<pre>200 OK
Content-Type: application/json

` + healthResponse + `</pre>
</html>`
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(page))
}
