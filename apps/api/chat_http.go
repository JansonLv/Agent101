package main

import (
	"encoding/json"
	"io"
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
			c.JSON(http.StatusInternalServerError, gin.H{"error": "chat failed"})
			return
		}
		c.JSON(http.StatusOK, resp)
	}
}
