package scheduler

import (
	"container/heap"
	"httpdns/types"
	"sync"
	"time"
)

// OptimizedScheduler 优化版调度器
type OptimizedScheduler struct {
	strategy Strategy
	mu       sync.RWMutex
	rrIndex  map[string]int

	// 性能优化
	healthyCache      sync.Map // map[string]*healthyCacheEntry
	healthyCacheTTL   time.Duration
	useTopKHeap       bool // 是否使用Top-K堆优化
}

// healthyCacheEntry 健康节点缓存条目
type healthyCacheEntry struct {
	nodes      []*types.Node
	lastUpdate time.Time
}

// NewOptimizedScheduler 创建优化版调度器
func NewOptimizedScheduler(strategy Strategy) *OptimizedScheduler {
	return &OptimizedScheduler{
		strategy:        strategy,
		rrIndex:         make(map[string]int),
		healthyCacheTTL: 5 * time.Second, // 健康节点缓存5秒
		useTopKHeap:     true,             // 默认启用Top-K优化
	}
}

// Schedule 调度节点（优化版）
func (s *OptimizedScheduler) Schedule(domain *types.Domain, client *types.ClientContext, count int) *types.ScheduleResult {
	// 使用缓存的健康节点
	healthyNodes := s.getCachedHealthyNodes(domain)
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
	case StrategySmartMultiFactor:
		if s.useTopKHeap && len(healthyNodes) > count*2 {
			// 节点数较多时使用Top-K堆优化
			selectedNodes = s.smartMultiFactorTopK(healthyNodes, client, count)
		} else {
			selectedNodes = s.smartMultiFactor(healthyNodes, client, count)
		}
	default:
		// 其他策略使用原实现
		scheduler := NewScheduler(s.strategy)
		return scheduler.Schedule(domain, client, count)
	}

	ips := make([]string, len(selectedNodes))
	for i, node := range selectedNodes {
		ips[i] = node.IP
	}

	return &types.ScheduleResult{
		IPs:       ips,
		TTL:       domain.TTL,
		Algorithm: string(s.strategy) + "_optimized",
		Timestamp: time.Now(),
	}
}

// getCachedHealthyNodes 获取缓存的健康节点
func (s *OptimizedScheduler) getCachedHealthyNodes(domain *types.Domain) []*types.Node {
	// 尝试从缓存读取
	if entry, ok := s.healthyCache.Load(domain.Name); ok {
		cached := entry.(*healthyCacheEntry)
		if time.Since(cached.lastUpdate) < s.healthyCacheTTL {
			return cached.nodes
		}
	}

	// 缓存过期或不存在，重新计算
	healthy := s.filterHealthyNodes(domain.Nodes)

	// 更新缓存
	s.healthyCache.Store(domain.Name, &healthyCacheEntry{
		nodes:      healthy,
		lastUpdate: time.Now(),
	})

	return healthy
}

// filterHealthyNodes 过滤健康节点
func (s *OptimizedScheduler) filterHealthyNodes(nodes []*types.Node) []*types.Node {
	healthy := make([]*types.Node, 0, len(nodes))
	for _, node := range nodes {
		if node.GetStatus() == types.StatusHealthy {
			healthy = append(healthy, node)
		}
	}
	return healthy
}

// smartMultiFactorTopK Top-K堆优化的智能多因子调度
func (s *OptimizedScheduler) smartMultiFactorTopK(nodes []*types.Node, client *types.ClientContext, k int) []*types.Node {
	if len(nodes) <= k {
		return nodes
	}

	// 初始化最小堆
	h := &scoredNodeHeap{}
	heap.Init(h)

	// 计算所有节点得分，维护Top-K
	for _, node := range nodes {
		score := s.calculateScore(node, client)

		if h.Len() < k {
			// 堆未满，直接插入
			heap.Push(h, scoredNode{node: node, score: score})
		} else if score > (*h)[0].score {
			// 当前得分大于堆顶（最小值），替换
			heap.Pop(h)
			heap.Push(h, scoredNode{node: node, score: score})
		}
	}

	// 提取结果（倒序，得分从高到低）
	result := make([]*types.Node, h.Len())
	for i := h.Len() - 1; i >= 0; i-- {
		result[i] = heap.Pop(h).(scoredNode).node
	}

	return result
}

// scoredNode 带得分的节点
type scoredNode struct {
	node  *types.Node
	score float64
}

// scoredNodeHeap 最小堆实现
type scoredNodeHeap []scoredNode

func (h scoredNodeHeap) Len() int           { return len(h) }
func (h scoredNodeHeap) Less(i, j int) bool { return h[i].score < h[j].score } // 最小堆
func (h scoredNodeHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func (h *scoredNodeHeap) Push(x interface{}) {
	*h = append(*h, x.(scoredNode))
}

func (h *scoredNodeHeap) Pop() interface{} {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]
	return x
}

// calculateScore 计算节点综合得分（复用原实现）
func (s *OptimizedScheduler) calculateScore(node *types.Node, client *types.ClientContext) float64 {
	// 复用原Scheduler的calculateScore逻辑
	scheduler := NewScheduler(s.strategy)
	return scheduler.calculateScore(node, client)
}

// smartMultiFactor 原版智能多因子（用于节点数较少的情况）
func (s *OptimizedScheduler) smartMultiFactor(nodes []*types.Node, client *types.ClientContext, count int) []*types.Node {
	scheduler := NewScheduler(s.strategy)
	return scheduler.smartMultiFactor(nodes, client, count)
}

// 性能统计
type SchedulerStats struct {
	TotalRequests   int64
	CacheHits       int64
	CacheMisses     int64
	AvgScoreTime    time.Duration
	TopKOptUsed     int64
	FullSortUsed    int64
}

var globalStats SchedulerStats
var statsMu sync.Mutex

// GetStats 获取性能统计
func GetStats() SchedulerStats {
	statsMu.Lock()
	defer statsMu.Unlock()
	return globalStats
}

// ResetStats 重置统计
func ResetStats() {
	statsMu.Lock()
	defer statsMu.Unlock()
	globalStats = SchedulerStats{}
}
