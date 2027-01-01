package main

import (
	_ "embed"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	healthPath = "/health"
	chatPath   = "/v1/chat"
)

func main() {
	handler, err := newHandler()
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              "127.0.0.1:8000",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Agent Platform API: http://%s/docs", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func newHandler() (http.Handler, error) {
	settings, err := loadSettings()
	if err != nil {
		return nil, err
	}
	provider, err := newProvider(settings)
	if err != nil {
		return nil, err
	}
	return newHandlerWithProvider(settings.Provider, provider), nil
}

type healthResponse struct {
	Status   string `json:"status"`
	Provider string `json:"provider"`
}

func newHandlerWithProvider(providerName string, provider ModelProvider) http.Handler {
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.RedirectTrailingSlash = false

	// 沿用 net/http 的 404 和 405 响应格式。
	router.NoRoute(gin.WrapF(http.NotFound))
	router.NoMethod(func(c *gin.Context) {
		http.Error(c.Writer, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
	})

	// 健康检查只报告启动时的选择，不探测模型服务。
	health := func(c *gin.Context) {
		c.JSON(http.StatusOK, healthResponse{Status: "ok", Provider: providerName})
	}
	router.GET(healthPath, health)
	router.HEAD(healthPath, health)
	router.GET("/docs", docs)
	router.HEAD("/docs", docs)

	service := NewChatService(provider)
	router.POST(chatPath, chatHandler(service))
	router.POST("/v1/summaries", summaryHandler(service))
	return router
}

//go:embed docs.html
var docsPage []byte

func docs(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", docsPage)
}
