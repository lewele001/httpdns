package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// TraceID 为每个请求生成唯一 TraceID，用于全链路追踪
func TraceID() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 优先使用客户端传递的 TraceID
		traceID := c.GetHeader("X-Trace-ID")
		if traceID == "" {
			traceID = uuid.New().String()
		}

		c.Set("trace_id", traceID)
		c.Header("X-Trace-ID", traceID)
		c.Next()
	}
}

// GetTraceID 从上下文获取 TraceID
func GetTraceID(c *gin.Context) string {
	if val, exists := c.Get("trace_id"); exists {
		return val.(string)
	}
	return ""
}
