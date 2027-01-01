package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

func chatHandler(service *ChatService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req ChatRequest
		decoder := json.NewDecoder(c.Request.Body)
		// 只接受一个 JSON 值，避免忽略有效请求后面追加的内容。
		if err := decoder.Decode(&req); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
			message := "invalid JSON request"
			if field, ok := err.(invalidChatField); ok {
				message = field.Error()
			}
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": message})
			return
		}
		if err := req.Validate(); err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
			return
		}

		resp, err := service.Chat(c.Request.Context(), req)
		if err != nil {
			writeServiceError(c, err, "chat failed")
			return
		}
		c.JSON(http.StatusOK, resp)
	}
}

// 只公开约定的错误码和固定说明，避免把上游正文或包装错误中的密钥带出接口。
var publicProviderMessages = map[string]string{
	"provider_timeout":          "模型服务响应超时",
	"provider_network_error":    "无法连接模型服务",
	"provider_http_error":       "模型服务返回了 HTTP 错误",
	"invalid_provider_response": "模型服务返回了无法识别的数据",
}

func writeServiceError(c *gin.Context, err error, fallback string) {
	var upstream *ProviderError
	var invalid *StructuredOutputError
	var code, message string
	switch {
	case errors.As(err, &upstream) && upstream != nil:
		code, message = upstream.Code, publicProviderMessages[upstream.Code]
	case errors.As(err, &invalid) && invalid != nil:
		code, message = "invalid_structured_output", invalid.Message
	}
	if message == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallback})
		return
	}

	runID := rand.Text()
	log.Printf("gateway request failed run_id=%s code=%s", runID, code)
	c.JSON(http.StatusBadGateway, gin.H{"code": code, "message": message, "run_id": runID})
}
