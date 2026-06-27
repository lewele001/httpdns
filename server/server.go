package server

import (
	"encoding/json"
	"httpdns/health"
	"httpdns/middleware"
	"httpdns/scheduler"
	"httpdns/types"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Server HTTPDNS服务器
type Server struct {
	router    *gin.Engine
	domains   map[string]*types.Domain
	scheduler *scheduler.Scheduler
	checker   *health.Checker
	mu        sync.RWMutex

	// Prometheus指标
	requestCounter  *prometheus.CounterVec
	latencyHist     *prometheus.HistogramVec
	scheduleCounter *prometheus.CounterVec
}

// NewServer 创建服务器
func NewServer(strategy scheduler.Strategy) *Server {
	// 生产环境关闭 Gin Debug 模式
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery()) // panic 恢复
	router.Use(middleware.TraceID()) // 全链路追踪

	// 全局限流（可选，Nginx 已限流时可去掉）
	// router.Use(middleware.GlobalRateLimit(10000, 20000))

	s := &Server{
		router:    router,
		domains:   make(map[string]*types.Domain),
		scheduler: scheduler.NewScheduler(strategy),
		checker:   health.NewChecker(10*1000000000, 5*1000000000), // 10s间隔，5s超时

		requestCounter: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: "httpdns_requests_total",
				Help: "Total number of HTTPDNS requests",
			},
			[]string{"domain", "status"},
		),

		latencyHist: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "httpdns_request_duration_seconds",
				Help:    "HTTPDNS request latency",
				Buckets: prometheus.DefBuckets,
			},
			[]string{"domain"},
		),

		scheduleCounter: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: "httpdns_schedule_total",
				Help: "Total number of schedule operations",
			},
			[]string{"algorithm", "domain"},
		),
	}

	prometheus.MustRegister(s.requestCounter)
	prometheus.MustRegister(s.latencyHist)
	prometheus.MustRegister(s.scheduleCounter)

	s.setupRoutes()
	return s
}

// setupRoutes 设置路由
func (s *Server) setupRoutes() {
	// 公开接口（无需认证）
	s.router.GET("/d", s.handleResolve)
	s.router.POST("/d", s.handleResolve)
	s.router.POST("/resolve", s.handleBatchResolve)
	s.router.GET("/health", s.handleHealth)

	// 内网接口（限制内网访问）
	internal := s.router.Group("/")
	internal.Use(middleware.InternalOnly())
	{
		internal.GET("/metrics", gin.WrapH(promhttp.Handler()))
	}

	// 管理接口（需要 API Key 认证）
	admin := s.router.Group("/admin")
	admin.Use(middleware.APIKeyAuth())
	{
		admin.POST("/domain", s.handleAddDomain)
		admin.GET("/domains", s.handleListDomains)
		admin.GET("/nodes/:domain", s.handleListNodes)
	}
}

// GetRouter 返回 Gin 路由器（供 main.go 优雅关闭使用）
func (s *Server) GetRouter() http.Handler {
	return s.router
}

// handleResolve 处理DNS解析请求
func (s *Server) handleResolve(c *gin.Context) {
	timer := prometheus.NewTimer(prometheus.ObserverFunc(func(v float64) {
		s.latencyHist.WithLabelValues(c.Query("dn")).Observe(v)
	}))
	defer timer.ObserveDuration()

	// 解析参数
	domainName := c.Query("dn")
	if domainName == "" {
		domainName = c.PostForm("dn")
	}

	if domainName == "" {
		s.requestCounter.WithLabelValues("", "error").Inc()
		c.JSON(http.StatusBadRequest, gin.H{"error": "域名参数缺失"})
		return
	}

	// 获取客户端IP
	clientIP := c.ClientIP()

	// 解析客户端上下文（实际应用中应从IP库查询）
	clientCtx := &types.ClientContext{
		IP:        clientIP,
		Region:    "default",
		ISP:       "default",
		Latitude:  39.9042, // 北京
		Longitude: 116.4074,
	}

	// 查询域名配置
	s.mu.RLock()
	domain, exists := s.domains[domainName]
	s.mu.RUnlock()

	if !exists {
		s.requestCounter.WithLabelValues(domainName, "not_found").Inc()
		c.JSON(http.StatusNotFound, gin.H{"error": "域名未配置"})
		return
	}

	// 调度节点
	count := 3 // 默认返回3个IP
	result := s.scheduler.Schedule(domain, clientCtx, count)

	s.scheduleCounter.WithLabelValues(result.Algorithm, domainName).Inc()
	s.requestCounter.WithLabelValues(domainName, "success").Inc()

	// 返回结果（兼容HTTPDNS格式）
	c.JSON(http.StatusOK, gin.H{
		"ips": strings.Join(result.IPs, ","),
		"ttl": result.TTL,
		"client_ip": clientIP,
	})
}

// handleBatchResolve 批量解析
func (s *Server) handleBatchResolve(c *gin.Context) {
	var req struct {
		Domains []string `json:"domains"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	clientIP := c.ClientIP()
	clientCtx := &types.ClientContext{
		IP:        clientIP,
		Region:    "default",
		ISP:       "default",
		Latitude:  39.9042,
		Longitude: 116.4074,
	}

	results := make(map[string]interface{})

	s.mu.RLock()
	for _, domainName := range req.Domains {
		if domain, exists := s.domains[domainName]; exists {
			result := s.scheduler.Schedule(domain, clientCtx, 3)
			results[domainName] = gin.H{
				"ips": result.IPs,
				"ttl": result.TTL,
			}
		} else {
			results[domainName] = gin.H{"error": "域名未配置"}
		}
	}
	s.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"results":   results,
		"client_ip": clientIP,
	})
}

// handleHealth 健康检查
func (s *Server) handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// handleAddDomain 添加域名配置
func (s *Server) handleAddDomain(c *gin.Context) {
	var domain types.Domain
	if err := c.ShouldBindJSON(&domain); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	s.mu.Lock()
	s.domains[domain.Name] = &domain
	s.mu.Unlock()

	log.Printf("添加域名配置: %s, 节点数: %d", domain.Name, len(domain.Nodes))
	c.JSON(http.StatusOK, gin.H{"message": "添加成功"})
}

// handleListDomains 列出所有域名
func (s *Server) handleListDomains(c *gin.Context) {
	s.mu.RLock()
	domains := make([]string, 0, len(s.domains))
	for name := range s.domains {
		domains = append(domains, name)
	}
	s.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{"domains": domains})
}

// handleListNodes 列出域名的所有节点
func (s *Server) handleListNodes(c *gin.Context) {
	domainName := c.Param("domain")

	s.mu.RLock()
	domain, exists := s.domains[domainName]
	s.mu.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "域名未配置"})
		return
	}

	nodes := make([]map[string]interface{}, len(domain.Nodes))
	for i, node := range domain.Nodes {
		metrics := node.GetMetrics()
		nodes[i] = map[string]interface{}{
			"ip":       node.IP,
			"region":   node.Region,
			"isp":      node.ISP,
			"weight":   node.Weight,
			"status":   node.GetStatus(),
			"rtt":      metrics.RTT.String(),
			"error_rate": metrics.ErrorRate,
		}
	}

	c.JSON(http.StatusOK, gin.H{"nodes": nodes})
}

// Start 启动服务器
func (s *Server) Start(addr string) error {
	// 启动健康检测
	domains := make([]*types.Domain, 0, len(s.domains))
	s.mu.RLock()
	for _, d := range s.domains {
		domains = append(domains, d)
	}
	s.mu.RUnlock()

	go s.checker.Start(domains)

	log.Printf("HTTPDNS服务器启动在 %s", addr)
	return s.router.Run(addr)
}

// LoadDomains 加载域名配置
func (s *Server) LoadDomains(data []byte) error {
	var domains []types.Domain
	if err := json.Unmarshal(data, &domains); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range domains {
		s.domains[domains[i].Name] = &domains[i]
		log.Printf("加载域名: %s, 节点数: %d", domains[i].Name, len(domains[i].Nodes))
	}

	return nil
}
