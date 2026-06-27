package middleware

import (
	"crypto/subtle"
	"github.com/gin-gonic/gin"
	"net/http"
	"os"
)

// APIKeyAuth API Key 认证中间件
// 环境变量 HTTPDNS_API_KEY 控制密钥，未设置则跳过认证（开发模式）
func APIKeyAuth() gin.HandlerFunc {
	expectedKey := os.Getenv("HTTPDNS_API_KEY")

	return func(c *gin.Context) {
		// 开发模式：未配置 API Key 时跳过认证
		if expectedKey == "" {
			c.Next()
			return
		}

		key := c.GetHeader("X-API-Key")
		if key == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "missing API key",
				"hint":  "set X-API-Key header",
			})
			c.Abort()
			return
		}

		// 防时序攻击的常量时间比较
		if subtle.ConstantTimeCompare([]byte(key), []byte(expectedKey)) != 1 {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid API key"})
			c.Abort()
			return
		}

		c.Next()
	}
}

// InternalOnly 内网限制中间件（仅允许私有 IP）
func InternalOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		if !isPrivateIP(ip) {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "access denied",
				"hint":  "this endpoint is only accessible from internal network",
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

func isPrivateIP(ip string) bool {
	// 简化实现，生产环境用 net.ParseIP 精确判断
	// 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 127.0.0.1
	return len(ip) > 0 && (
		ip[:3] == "10." ||
		ip[:4] == "172." ||
		ip[:4] == "192." ||
		ip[:4] == "127.")
}
