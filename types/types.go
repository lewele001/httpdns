package types

import (
	"sync"
	"time"
)

// Node CDN节点信息
type Node struct {
	IP        string    `json:"ip"`
	Region    string    `json:"region"`     // 地理区域
	ISP       string    `json:"isp"`        // 运营商
	Weight    int       `json:"weight"`     // 权重
	Latitude  float64   `json:"latitude"`   // 纬度
	Longitude float64   `json:"longitude"`  // 经度
	Status    NodeStatus `json:"status"`

	mu         sync.RWMutex
	metrics    *NodeMetrics
	lastCheck  time.Time
}

// NodeStatus 节点状态
type NodeStatus int

const (
	StatusHealthy NodeStatus = iota
	StatusDegraded
	StatusUnhealthy
)

// NodeMetrics 节点指标
type NodeMetrics struct {
	RTT             time.Duration // 往返时延
	PacketLoss      float64       // 丢包率
	ActiveConns     int           // 活跃连接数
	CPUUsage        float64       // CPU使用率
	BandwidthUsage  float64       // 带宽使用率
	ErrorRate       float64       // 错误率
	SuccessCount    int64         // 成功次数
	FailCount       int64         // 失败次数
	LastUpdateTime  time.Time
}

// UpdateMetrics 更新节点指标
func (n *Node) UpdateMetrics(m *NodeMetrics) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.metrics = m
	n.lastCheck = time.Now()
}

// GetMetrics 获取节点指标
func (n *Node) GetMetrics() *NodeMetrics {
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.metrics == nil {
		return &NodeMetrics{}
	}
	return n.metrics
}

// SetStatus 设置节点状态
func (n *Node) SetStatus(status NodeStatus) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.Status = status
}

// GetStatus 获取节点状态
func (n *Node) GetStatus() NodeStatus {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.Status
}

// Domain 域名配置
type Domain struct {
	Name  string   `json:"name"`
	Nodes []*Node  `json:"nodes"`
	TTL   int      `json:"ttl"` // DNS TTL
}

// ClientContext 客户端上下文
type ClientContext struct {
	IP        string
	Region    string
	ISP       string
	Latitude  float64
	Longitude float64
}

// ScheduleResult 调度结果
type ScheduleResult struct {
	IPs       []string
	TTL       int
	Algorithm string
	Timestamp time.Time
}
