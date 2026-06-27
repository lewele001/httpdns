package health

import (
	"context"
	"httpdns/types"
	"log"
	"net"
	"net/http"
	"sync"
	"time"
)

// Checker 健康检测器
type Checker struct {
	interval      time.Duration
	timeout       time.Duration
	httpClient    *http.Client
	ctx           context.Context
	cancel        context.CancelFunc
	mu            sync.RWMutex
}

// NewChecker 创建健康检测器
func NewChecker(interval, timeout time.Duration) *Checker {
	ctx, cancel := context.WithCancel(context.Background())
	return &Checker{
		interval: interval,
		timeout:  timeout,
		httpClient: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		ctx:    ctx,
		cancel: cancel,
	}
}

// Start 启动健康检测
func (c *Checker) Start(domains []*types.Domain) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	log.Printf("健康检测启动，检测间隔: %v", c.interval)

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			c.checkAllNodes(domains)
		}
	}
}

// Stop 停止健康检测
func (c *Checker) Stop() {
	c.cancel()
}

// checkAllNodes 检测所有节点
func (c *Checker) checkAllNodes(domains []*types.Domain) {
	var wg sync.WaitGroup

	for _, domain := range domains {
		for _, node := range domain.Nodes {
			wg.Add(1)
			go func(n *types.Node) {
				defer wg.Done()
				c.checkNode(n)
			}(node)
		}
	}

	wg.Wait()
}

// checkNode 检测单个节点
func (c *Checker) checkNode(node *types.Node) {
	metrics := &types.NodeMetrics{
		LastUpdateTime: time.Now(),
	}

	// TCP连接检测
	tcpStart := time.Now()
	conn, err := net.DialTimeout("tcp", node.IP+":80", c.timeout)
	if err != nil {
		metrics.FailCount++
		node.SetStatus(types.StatusUnhealthy)
		node.UpdateMetrics(metrics)
		log.Printf("节点 %s TCP检测失败: %v", node.IP, err)
		return
	}
	conn.Close()
	metrics.RTT = time.Since(tcpStart)

	// HTTP健康检查
	httpStart := time.Now()
	resp, err := c.httpClient.Get("http://" + node.IP + "/health")
	if err != nil {
		metrics.FailCount++
		node.SetStatus(types.StatusDegraded)
		node.UpdateMetrics(metrics)
		log.Printf("节点 %s HTTP检测失败: %v", node.IP, err)
		return
	}
	defer resp.Body.Close()

	metrics.RTT = time.Since(httpStart)

	if resp.StatusCode == http.StatusOK {
		metrics.SuccessCount++
		node.SetStatus(types.StatusHealthy)
	} else {
		metrics.FailCount++
		node.SetStatus(types.StatusDegraded)
	}

	// 计算错误率
	total := metrics.SuccessCount + metrics.FailCount
	if total > 0 {
		metrics.ErrorRate = float64(metrics.FailCount) / float64(total)
	}

	node.UpdateMetrics(metrics)

	log.Printf("节点 %s 检测完成: RTT=%v, Status=%d",
		node.IP, metrics.RTT, node.GetStatus())
}

// GetHealthyNodes 获取健康节点
func (c *Checker) GetHealthyNodes(nodes []*types.Node) []*types.Node {
	var healthy []*types.Node
	for _, node := range nodes {
		if node.GetStatus() == types.StatusHealthy {
			healthy = append(healthy, node)
		}
	}
	return healthy
}

// CheckNodeOnDemand 按需检测节点（被动检测）
func (c *Checker) CheckNodeOnDemand(node *types.Node, success bool) {
	metrics := node.GetMetrics()

	if success {
		metrics.SuccessCount++
		if node.GetStatus() != types.StatusHealthy {
			node.SetStatus(types.StatusHealthy)
		}
	} else {
		metrics.FailCount++

		// 根据错误率调整状态
		total := metrics.SuccessCount + metrics.FailCount
		if total > 0 {
			errorRate := float64(metrics.FailCount) / float64(total)
			metrics.ErrorRate = errorRate

			if errorRate > 0.5 {
				node.SetStatus(types.StatusUnhealthy)
			} else if errorRate > 0.2 {
				node.SetStatus(types.StatusDegraded)
			}
		}
	}

	metrics.LastUpdateTime = time.Now()
	node.UpdateMetrics(metrics)
}
