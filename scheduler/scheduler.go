package scheduler

import (
	"httpdns/types"
	"math"
	"sort"
	"sync"
	"time"
)

// Strategy 调度策略
type Strategy string

const (
	StrategyRoundRobin     Strategy = "round_robin"
	StrategyWeightedRR     Strategy = "weighted_rr"
	StrategyLeastConn      Strategy = "least_conn"
	StrategyGeolocation    Strategy = "geolocation"
	StrategyLatency        Strategy = "latency"
	StrategySmartMultiFactor Strategy = "smart_multi_factor"
)

// Scheduler 调度器
type Scheduler struct {
	strategy Strategy
	mu       sync.RWMutex
	rrIndex  map[string]int // Round Robin索引
}

// NewScheduler 创建调度器
func NewScheduler(strategy Strategy) *Scheduler {
	return &Scheduler{
		strategy: strategy,
		rrIndex:  make(map[string]int),
	}
}

// Schedule 调度节点
func (s *Scheduler) Schedule(domain *types.Domain, client *types.ClientContext, count int) *types.ScheduleResult {
	healthyNodes := s.filterHealthyNodes(domain.Nodes)
	if len(healthyNodes) == 0 {
		return &types.ScheduleResult{
			IPs:       []string{},
			TTL:       domain.TTL,
			Algorithm: string(s.strategy),
			Timestamp: time.Now(),
		}
	}

	var selectedNodes []*types.Node

	switch s.strategy {
	case StrategyRoundRobin:
		selectedNodes = s.roundRobin(domain.Name, healthyNodes, count)
	case StrategyWeightedRR:
		selectedNodes = s.weightedRoundRobin(healthyNodes, count)
	case StrategyLeastConn:
		selectedNodes = s.leastConnection(healthyNodes, count)
	case StrategyGeolocation:
		selectedNodes = s.geolocation(healthyNodes, client, count)
	case StrategyLatency:
		selectedNodes = s.latencyBased(healthyNodes, count)
	case StrategySmartMultiFactor:
		selectedNodes = s.smartMultiFactor(healthyNodes, client, count)
	default:
		selectedNodes = s.roundRobin(domain.Name, healthyNodes, count)
	}

	ips := make([]string, len(selectedNodes))
	for i, node := range selectedNodes {
		ips[i] = node.IP
	}

	return &types.ScheduleResult{
		IPs:       ips,
		TTL:       domain.TTL,
		Algorithm: string(s.strategy),
		Timestamp: time.Now(),
	}
}

// filterHealthyNodes 过滤健康节点
func (s *Scheduler) filterHealthyNodes(nodes []*types.Node) []*types.Node {
	var healthy []*types.Node
	for _, node := range nodes {
		if node.GetStatus() == types.StatusHealthy {
			healthy = append(healthy, node)
		}
	}
	return healthy
}

// roundRobin 轮询调度
func (s *Scheduler) roundRobin(domainName string, nodes []*types.Node, count int) []*types.Node {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.rrIndex[domainName]; !exists {
		s.rrIndex[domainName] = 0
	}

	result := make([]*types.Node, 0, count)
	for i := 0; i < count && i < len(nodes); i++ {
		idx := (s.rrIndex[domainName] + i) % len(nodes)
		result = append(result, nodes[idx])
	}

	s.rrIndex[domainName] = (s.rrIndex[domainName] + count) % len(nodes)
	return result
}

// weightedRoundRobin 加权轮询
func (s *Scheduler) weightedRoundRobin(nodes []*types.Node, count int) []*types.Node {
	type weightedNode struct {
		node          *types.Node
		currentWeight int
	}

	weighted := make([]*weightedNode, len(nodes))
	totalWeight := 0
	for i, node := range nodes {
		weighted[i] = &weightedNode{
			node:          node,
			currentWeight: 0,
		}
		totalWeight += node.Weight
	}

	result := make([]*types.Node, 0, count)
	for i := 0; i < count; i++ {
		maxWeight := -1
		var selected *weightedNode

		for _, wn := range weighted {
			wn.currentWeight += wn.node.Weight
			if wn.currentWeight > maxWeight {
				maxWeight = wn.currentWeight
				selected = wn
			}
		}

		if selected != nil {
			result = append(result, selected.node)
			selected.currentWeight -= totalWeight
		}
	}

	return result
}

// leastConnection 最少连接调度
func (s *Scheduler) leastConnection(nodes []*types.Node, count int) []*types.Node {
	sorted := make([]*types.Node, len(nodes))
	copy(sorted, nodes)

	sort.Slice(sorted, func(i, j int) bool {
		metricsI := sorted[i].GetMetrics()
		metricsJ := sorted[j].GetMetrics()
		return metricsI.ActiveConns < metricsJ.ActiveConns
	})

	if count > len(sorted) {
		count = len(sorted)
	}
	return sorted[:count]
}

// geolocation 地理位置调度
func (s *Scheduler) geolocation(nodes []*types.Node, client *types.ClientContext, count int) []*types.Node {
	type nodeDistance struct {
		node     *types.Node
		distance float64
	}

	distances := make([]nodeDistance, len(nodes))
	for i, node := range nodes {
		// 计算地理距离（使用Haversine公式）
		distance := haversineDistance(
			client.Latitude, client.Longitude,
			node.Latitude, node.Longitude,
		)
		distances[i] = nodeDistance{
			node:     node,
			distance: distance,
		}
	}

	sort.Slice(distances, func(i, j int) bool {
		return distances[i].distance < distances[j].distance
	})

	result := make([]*types.Node, 0, count)
	for i := 0; i < count && i < len(distances); i++ {
		result = append(result, distances[i].node)
	}

	return result
}

// latencyBased 基于延迟的调度
func (s *Scheduler) latencyBased(nodes []*types.Node, count int) []*types.Node {
	sorted := make([]*types.Node, len(nodes))
	copy(sorted, nodes)

	sort.Slice(sorted, func(i, j int) bool {
		metricsI := sorted[i].GetMetrics()
		metricsJ := sorted[j].GetMetrics()
		return metricsI.RTT < metricsJ.RTT
	})

	if count > len(sorted) {
		count = len(sorted)
	}
	return sorted[:count]
}

// smartMultiFactor 智能多因子调度
func (s *Scheduler) smartMultiFactor(nodes []*types.Node, client *types.ClientContext, count int) []*types.Node {
	type scoredNode struct {
		node  *types.Node
		score float64
	}

	scored := make([]scoredNode, len(nodes))
	for i, node := range nodes {
		score := s.calculateScore(node, client)
		scored[i] = scoredNode{
			node:  node,
			score: score,
		}
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})

	result := make([]*types.Node, 0, count)
	for i := 0; i < count && i < len(scored); i++ {
		result = append(result, scored[i].node)
	}

	return result
}

// calculateScore 计算节点综合得分
func (s *Scheduler) calculateScore(node *types.Node, client *types.ClientContext) float64 {
	metrics := node.GetMetrics()

	// 权重配置
	const (
		weightLatency    = 0.30 // 延迟权重
		weightGeo        = 0.25 // 地理位置权重
		weightLoad       = 0.20 // 负载权重
		weightError      = 0.15 // 错误率权重
		weightBandwidth  = 0.10 // 带宽权重
	)

	// 延迟得分（越低越好，归一化到0-100）
	latencyScore := 100.0
	if metrics.RTT > 0 {
		latencyScore = math.Max(0, 100.0-float64(metrics.RTT.Milliseconds()))
	}

	// 地理位置得分（距离越近越好）
	distance := haversineDistance(
		client.Latitude, client.Longitude,
		node.Latitude, node.Longitude,
	)
	geoScore := math.Max(0, 100.0-distance/100.0) // 归一化

	// 负载得分（CPU和连接数越低越好）
	loadScore := 100.0 - metrics.CPUUsage
	if metrics.ActiveConns > 0 {
		loadScore = loadScore * 0.5 + (100.0-math.Min(100, float64(metrics.ActiveConns)/10.0))*0.5
	}

	// 错误率得分（越低越好）
	errorScore := (1.0 - metrics.ErrorRate) * 100.0

	// 带宽得分（使用率适中最好，过高或过低都不好）
	bandwidthScore := 100.0 - math.Abs(metrics.BandwidthUsage-50.0)*2.0

	// 加权综合得分
	totalScore := latencyScore*weightLatency +
		geoScore*weightGeo +
		loadScore*weightLoad +
		errorScore*weightError +
		bandwidthScore*weightBandwidth

	// 根据节点权重调整
	totalScore = totalScore * (float64(node.Weight) / 100.0)

	return totalScore
}

// haversineDistance 计算两点间地理距离（公里）
func haversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadius = 6371.0 // 地球半径（公里）

	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLon := (lon2 - lon1) * math.Pi / 180.0

	lat1 = lat1 * math.Pi / 180.0
	lat2 = lat2 * math.Pi / 180.0

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Sin(dLon/2)*math.Sin(dLon/2)*math.Cos(lat1)*math.Cos(lat2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return earthRadius * c
}
