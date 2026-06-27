package middleware

import (
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
	"net/http"
	"sync"
)

// RateLimiter 基于 Token Bucket 的限流器
type RateLimiter struct {
	limiters sync.Map // key: clientIP, value: *rate.Limiter
	rate     rate.Limit
	burst    int
}

// NewRateLimiter 创建限流器
// r: 每秒允许的请求数（QPS）
// b: burst 突发流量容量
func NewRateLimiter(r float64, b int) *RateLimiter {
	return &RateLimiter{
		rate:  rate.Limit(r),
		burst: b,
	}
}

// Limit 限流中间件
func (rl *RateLimiter) Limit() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		limiter := rl.getLimiter(ip)

		if !limiter.Allow() {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded",
				"hint":  "please slow down",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

func (rl *RateLimiter) getLimiter(key string) *rate.Limiter {
	if val, exists := rl.limiters.Load(key); exists {
		return val.(*rate.Limiter)
	}

	limiter := rate.NewLimiter(rl.rate, rl.burst)
	rl.limiters.Store(key, limiter)
	return limiter
}

// GlobalRateLimit 全局限流（不区分 IP）
func GlobalRateLimit(r float64, b int) gin.HandlerFunc {
	limiter := rate.NewLimiter(rate.Limit(r), b)

	return func(c *gin.Context) {
		if !limiter.Allow() {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "server overloaded"})
			c.Abort()
			return
		}
		c.Next()
	}
}
