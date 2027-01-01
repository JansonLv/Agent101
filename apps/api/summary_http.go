package main

import (
	"encoding/json/v2"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

func summaryHandler(service *ChatService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req SummaryRequest
		if err := json.UnmarshalRead(c.Request.Body, &req); err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid JSON request"})
			return
		}
		if err := binding.Validator.ValidateStruct(req); err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "text must contain 10 to 10000 characters"})
			return
		}

		resp, err := service.Summarize(c.Request.Context(), req)
		if err != nil {
			writeServiceError(c, err, "summary failed")
			return
		}
		c.JSON(http.StatusOK, resp)
	}
}
