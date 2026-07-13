package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// respondError 写入统一的错误响应：{"status": "error", "message": ...}
func respondError(c *gin.Context, code int, message string) {
	c.JSON(code, gin.H{"status": "error", "message": message})
}

// respondOK 写入统一的成功响应：{"status": "ok"}
func respondOK(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
