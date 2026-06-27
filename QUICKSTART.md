# HTTPDNS智能调度系统 - 快速开始

## 5分钟快速体验

### 步骤1: 编译运行

```bash
# 确保已安装Go 1.21+
go version

# 下载依赖
go mod download

# 编译
go build -o httpdns main.go

# 运行（使用智能多因子策略）
./httpdns
```

输出:
```
启动HTTPDNS服务器...
监听地址: :8080
调度策略: smart_multi_factor
加载域名: cdn.example.com, 节点数: 4
加载域名: static.example.com, 节点数: 2
健康检测启动，检测间隔: 10s
HTTPDNS服务器启动在 :8080
```

### 步骤2: 测试解析

```bash
# 解析域名
curl "http://localhost:8080/d?dn=cdn.example.com"

# 返回结果示例
{
  "ips": "1.2.3.4,5.6.7.8,9.10.11.12",
  "ttl": 60,
  "client_ip": "127.0.0.1"
}
```

### 步骤3: 查看节点状态

```bash
curl http://localhost:8080/admin/nodes/cdn.example.com | jq .
```

### 步骤4: 查看监控指标

```bash
curl http://localhost:8080/metrics
```

## 核心功能演示

### 1. 不同调度策略对比

```bash
# 轮询策略
./httpdns -strategy round_robin

# 地理位置策略
./httpdns -strategy geolocation

# 延迟优先策略
./httpdns -strategy latency

# 智能多因子策略（推荐）
./httpdns -strategy smart_multi_factor
```

### 2. 批量解析测试

```bash
curl -X POST http://localhost:8080/resolve \
  -H "Content-Type: application/json" \
  -d '{
    "domains": ["cdn.example.com", "static.example.com"]
  }' | jq .
```

### 3. 动态添加域名

```bash
curl -X POST http://localhost:8080/admin/domain \
  -H "Content-Type: application/json" \
  -d '{
    "name": "video.example.com",
    "ttl": 120,
    "nodes": [
      {
        "ip": "192.168.1.100",
        "region": "华东",
        "isp": "电信",
        "weight": 100,
        "latitude": 31.2304,
        "longitude": 121.4737
      }
    ]
  }'
```

### 4. 性能压测

```bash
# 安装ab工具
sudo apt-get install apache2-utils  # Ubuntu/Debian
# 或
brew install apache-bench            # macOS

# 执行压测
chmod +x examples/benchmark.sh
./examples/benchmark.sh
```

### 5. Go客户端示例

```bash
# 修复import
chmod +x examples/fix_import.sh
./examples/fix_import.sh

# 运行示例
go run examples/client_example.go
```

## 调度策略实战对比

### 场景1: 用户分布在全国各地

**推荐策略**: `geolocation` 或 `smart_multi_factor`

启动服务:
```bash
./httpdns -strategy geolocation
```

测试效果:
```bash
# 模拟北京用户
curl "http://localhost:8080/d?dn=cdn.example.com"
# 预期返回: 华北节点优先

# 模拟上海用户（实际需要改客户端IP）
# 预期返回: 华东节点优先
```

### 场景2: 少数高性能服务器 + 多数普通服务器

**推荐策略**: `weighted_rr`

配置示例:
```json
{
  "nodes": [
    {"ip": "1.2.3.4", "weight": 100},  // 高性能
    {"ip": "5.6.7.8", "weight": 100},  // 高性能
    {"ip": "9.10.11.12", "weight": 50}, // 普通
    {"ip": "13.14.15.16", "weight": 30} // 较弱
  ]
}
```

### 场景3: 延迟敏感的流媒体服务

**推荐策略**: `latency` 或 `smart_multi_factor`

```bash
./httpdns -strategy latency
```

健康检测会持续测量RTT，自动选择延迟最低的节点。

### 场景4: WebSocket长连接服务

**推荐策略**: `least_conn`

```bash
./httpdns -strategy least_conn
```

自动将新连接分配到活跃连接数最少的节点。

## 监控与可视化

### Prometheus + Grafana快速搭建

```bash
# 创建docker-compose.yml
cat > docker-compose.yml << 'EOF'
version: '3.8'
services:
  httpdns:
    build: .
    ports:
      - "8080:8080"
    volumes:
      - ./config:/root/config

  prometheus:
    image: prom/prometheus
    ports:
      - "9090:9090"
    volumes:
      - ./prometheus.yml:/etc/prometheus/prometheus.yml

  grafana:
    image: grafana/grafana
    ports:
      - "3000:3000"
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=admin
EOF

# Prometheus配置
cat > prometheus.yml << 'EOF'
global:
  scrape_interval: 15s

scrape_configs:
  - job_name: 'httpdns'
    static_configs:
      - targets: ['httpdns:8080']
EOF

# 启动
docker-compose up -d

# 访问
# Prometheus: http://localhost:9090
# Grafana: http://localhost:3000 (admin/admin)
```

### 关键指标查询

在Prometheus中执行:

```promql
# QPS
rate(httpdns_requests_total[1m])

# P99延迟
histogram_quantile(0.99, httpdns_request_duration_seconds_bucket)

# 成功率
sum(rate(httpdns_requests_total{status="success"}[5m])) / 
sum(rate(httpdns_requests_total[5m]))

# 各策略使用情况
httpdns_schedule_total
```

## 常见问题

### Q1: 如何修改配置不重启?

目前需要重启。未来版本将支持热加载:
```bash
# 修改配置
vim config/domains.json

# 优雅重启
kill -HUP $(pgrep httpdns)
```

### Q2: 健康检测失败怎么办?

检查节点IP是否可达:
```bash
# TCP测试
telnet 1.2.3.4 80

# HTTP测试
curl http://1.2.3.4/health
```

修改配置中的节点IP为可用的测试地址。

### Q3: 如何集成到现有系统?

客户端代码示例:
```python
import requests

def resolve_httpdns(domain):
    resp = requests.get(f'http://httpdns-server:8080/d?dn={domain}')
    data = resp.json()
    ips = data['ips'].split(',')
    return ips[0]  # 使用第一个IP

# 使用
cdn_ip = resolve_httpdns('cdn.example.com')
url = f'http://{cdn_ip}/resource/video.mp4'
```

### Q4: 生产环境部署建议?

1. **多实例**: 至少3个实例
2. **负载均衡**: 使用Nginx/LVS
3. **监控告警**: 配置Prometheus AlertManager
4. **日志收集**: ELK/Loki
5. **配置管理**: Git版本控制
6. **灰度发布**: 逐步替换实例

## 性能基准

测试环境: 4核8G, Go 1.21, 4节点配置

| 并发数 | QPS | P99延迟 | CPU占用 |
|--------|-----|---------|---------|
| 10     | 8000  | 2ms   | 15%     |
| 100    | 45000 | 5ms   | 60%     |
| 500    | 80000 | 12ms  | 95%     |

## 下一步

- 📖 阅读完整文档: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- 🚀 生产部署指南: [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)
- 💡 查看更多示例: [examples/](examples/)
- 🐛 报告问题: GitHub Issues

## 快速命令参考

```bash
# 基础操作
make build          # 编译
make run            # 运行
make test           # 测试
make clean          # 清理

# Docker操作
make docker-build   # 构建镜像
make docker-run     # 运行容器

# 日志查看
./httpdns 2>&1 | tee httpdns.log

# 后台运行
nohup ./httpdns > httpdns.log 2>&1 &

# 停止服务
pkill httpdns
```

祝你使用愉快! 🎉
