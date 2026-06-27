package store

import (
	"context"
	"encoding/json"
	"fmt"
	"httpdns/types"
	"time"
)

const (
	domainKeyPrefix = "httpdns:domain:"
	domainSetKey    = "httpdns:domains"
)

// RedisClient 依赖的最小接口，方便测试时 mock
type RedisClient interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string, ttl time.Duration) error
	SAdd(ctx context.Context, key string, member string) error
	SMembers(ctx context.Context, key string) ([]string, error)
	Del(ctx context.Context, keys ...string) error
	Publish(ctx context.Context, channel string, message string) error
	Subscribe(ctx context.Context, channel string) (<-chan string, func(), error)
}

// DomainStore 域名配置存储，支持内存和 Redis 两种后端
type DomainStore struct {
	redis   RedisClient  // nil 时退化为纯内存模式
	ttl     time.Duration
	onChange func(domains []*types.Domain) // 配置变更回调
}

// NewMemoryStore 纯内存存储（单实例场景）
func NewMemoryStore() *DomainStore {
	return &DomainStore{ttl: 0}
}

// NewRedisStore Redis 存储（多实例共享配置）
func NewRedisStore(client RedisClient, ttl time.Duration) *DomainStore {
	return &DomainStore{redis: client, ttl: ttl}
}

// OnChange 注册配置变更回调，多实例通过 Redis Pub/Sub 同步
func (s *DomainStore) OnChange(fn func(domains []*types.Domain)) {
	s.onChange = fn
}

// Save 保存域名配置
func (s *DomainStore) Save(ctx context.Context, domain *types.Domain) error {
	if s.redis == nil {
		return nil // 内存模式由调用方自己管理
	}

	data, err := json.Marshal(domain)
	if err != nil {
		return fmt.Errorf("序列化域名配置失败: %w", err)
	}

	key := domainKeyPrefix + domain.Name
	if err := s.redis.Set(ctx, key, string(data), s.ttl); err != nil {
		return fmt.Errorf("写入 Redis 失败: %w", err)
	}

	if err := s.redis.SAdd(ctx, domainSetKey, domain.Name); err != nil {
		return fmt.Errorf("更新域名集合失败: %w", err)
	}

	// 发布变更通知，让其他实例感知
	return s.redis.Publish(ctx, "httpdns:config_changed", domain.Name)
}

// Load 加载单个域名配置
func (s *DomainStore) Load(ctx context.Context, name string) (*types.Domain, error) {
	if s.redis == nil {
		return nil, nil
	}

	data, err := s.redis.Get(ctx, domainKeyPrefix+name)
	if err != nil {
		return nil, fmt.Errorf("从 Redis 读取失败: %w", err)
	}
	if data == "" {
		return nil, nil
	}

	var domain types.Domain
	if err := json.Unmarshal([]byte(data), &domain); err != nil {
		return nil, fmt.Errorf("反序列化失败: %w", err)
	}
	return &domain, nil
}

// LoadAll 加载所有域名配置
func (s *DomainStore) LoadAll(ctx context.Context) ([]*types.Domain, error) {
	if s.redis == nil {
		return nil, nil
	}

	names, err := s.redis.SMembers(ctx, domainSetKey)
	if err != nil {
		return nil, fmt.Errorf("获取域名列表失败: %w", err)
	}

	domains := make([]*types.Domain, 0, len(names))
	for _, name := range names {
		domain, err := s.Load(ctx, name)
		if err != nil {
			return nil, err
		}
		if domain != nil {
			domains = append(domains, domain)
		}
	}
	return domains, nil
}

// Delete 删除域名配置
func (s *DomainStore) Delete(ctx context.Context, name string) error {
	if s.redis == nil {
		return nil
	}
	if err := s.redis.Del(ctx, domainKeyPrefix+name); err != nil {
		return err
	}
	return s.redis.Publish(ctx, "httpdns:config_changed", "delete:"+name)
}

// WatchChanges 订阅配置变更（阻塞，在 goroutine 中调用）
// 收到通知后重新从 Redis 全量加载并调用 onChange 回调
func (s *DomainStore) WatchChanges(ctx context.Context) {
	if s.redis == nil || s.onChange == nil {
		return
	}

	ch, cancel, err := s.redis.Subscribe(ctx, "httpdns:config_changed")
	if err != nil {
		return
	}
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ch:
			if !ok {
				return
			}
			domains, err := s.LoadAll(ctx)
			if err != nil {
				continue
			}
			s.onChange(domains)
		}
	}
}
