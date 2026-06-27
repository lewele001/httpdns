# HTTPDNS 智能路由调度系统

基于Go语言开发的高性能HTTPDNS智能调度系统，支持多种调度策略和健康检测。

## ⚠️ 重要声明

**文档中的性能数据（80,000 QPS等）均为理论预估值，非实测数据！**

- 实际性能可能有±30-50%偏差
- 生产使用前请参考 [实测指南](docs/REAL_BENCHMARK_GUIDE.md) 进行压测验证
- 详见 [性能数据声明](PERFORMANCE_DISCLAIMER.md)

## 核心特性

### 1. 多种调度策略
- **轮询 (Round Robin)**: 简单轮询分配
- **加权轮询 (Weighted RR)**: 基于权重的轮询
- **最少连接 (Least Connection)**: 优先分配到连接数最少的节点
- **地理位置 (Geolocation)**: 基于地理距离就近调度
- **延迟优先 (Latency)**: 基于RTT延迟调度
- **智能多因子 (Smart Multi-Factor)**: 综合多个因素的智能调度 ⭐推荐

### 2. 健康检测
- **主动检测**: 定期TCP/HTTP健康探测
- **被动检测**: 实时监控访问成功率
- **多维度指标**: RTT、丢包率、错误率、CPU、带宽等

### 3. 智能多因子调度算法

综合评分模型：
```
总分 = 延迟得分(30%) + 地理得分(25%) + 负载得分(20%) + 
       错误率得分(15%) + 带宽得分(10%)
```

各因子说明：
- **延迟因子**: RTT越低得分越高
- **地理因子**: 使用Haversine公式计算物理距离
- **负载因子**: 综合CPU使用率和活跃连接数
- **错误率因子**: 历史成功率统计
- **带宽因子**: 适中使用率得分最高

## 项目结构

```
.
├── main.go              # 程序入口
├── types/               # 数据类型定义
│   └── types.go
├── health/              # 健康检测模块
│   └── checker.go
├── scheduler/           # 调度算法模块
│   └── scheduler.go
├── server/              # HTTP服务模块
│   └── server.go
└── config/              # 配置文件
    ├── config.yaml
    └── domains.json
```

## 快速开始

### 1. 安装依赖
```bash
go mod download
```

### 2. 配置域名
编辑 `config/domains.json`：
```json
[
  {
    "name": "cdn.example.com",
    "ttl": 60,
    "nodes": [
      {
        "ip": "1.2.3.4",
        "region": "华北",
        "isp": "联通",
        "weight": 100,
        "latitude": 39.9042,
        "longitude": 116.4074,
        "status": 0
      }
    ]
  }
]
```

### 3. 启动服务
```bash
# 使用默认配置
go run main.go

# 自定义参数
go run main.go -addr :9090 -strategy smart_multi_factor -config config/domains.json
```

## API 接口

### 1. DNS解析（GET/POST）
```bash
# GET请求
curl "http://localhost:8080/d?dn=cdn.example.com"

# POST请求
curl -X POST "http://localhost:8080/d" -d "dn=cdn.example.com"

# 响应示例
{
  "ips": "1.2.3.4,5.6.7.8,9.10.11.12",
  "ttl": 60,
  "client_ip": "127.0.0.1"
}
```

### 2. 批量解析
```bash
curl -X POST http://localhost:8080/resolve \
  -H "Content-Type: application/json" \
  -d '{
    "domains": ["cdn.example.com", "static.example.com"]
  }'

# 响应示例
{
  "results": {
    "cdn.example.com": {
      "ips": ["1.2.3.4", "5.6.7.8"],
      "ttl": 60
    },
    "static.example.com": {
      "ips": ["17.18.19.20", "21.22.23.24"],
      "ttl": 300
    }
  },
  "client_ip": "127.0.0.1"
}
```

### 3. 管理接口

#### 添加域名
```bash
curl -X POST http://localhost:8080/admin/domain \
  -H "Content-Type: application/json" \
  -d '{
    "name": "new.example.com",
    "ttl": 120,
    "nodes": [
      {
        "ip": "192.168.1.1",
        "region": "华北",
        "isp": "电信",
        "weight": 100,
        "latitude": 39.9042,
        "longitude": 116.4074
      }
    ]
  }'
```

#### 查询所有域名
```bash
curl http://localhost:8080/admin/domains
```

#### 查询域名节点状态
```bash
curl http://localhost:8080/admin/nodes/cdn.example.com
```

### 4. 健康检查
```bash
curl http://localhost:8080/health
```

### 5. Prometheus监控指标
```bash
curl http://localhost:8080/metrics
```

## 监控指标

系统提供以下Prometheus指标：

- `httpdns_requests_total`: 请求总数（按域名和状态分类）
- `httpdns_request_duration_seconds`: 请求延迟直方图
- `httpdns_schedule_total`: 调度操作总数（按算法和域名分类）

## 调度策略对比

| 策略 | 适用场景 | 优点 | 缺点 |
|------|---------|------|------|
| Round Robin | 节点性能相近 | 简单、公平 | 不考虑节点差异 |
| Weighted RR | 节点性能不同 | 按权重分配 | 需要手动配置权重 |
| Least Conn | 长连接场景 | 负载均衡好 | 不考虑地理位置 |
| Geolocation | 用户分布广 | 延迟低 | 不考虑节点负载 |
| Latency | 网络质量关键 | RTT最优 | 可能集中到少数节点 |
| **Smart Multi-Factor** | **生产环境推荐** | **综合最优** | **计算开销稍大** |

## 性能特点

- 并发健康检测，支持大规模节点
- 调度算法时间复杂度: O(n log n)
- 支持每秒数万次DNS查询
- 内存占用低，无状态设计

## 扩展建议

1. **IP库集成**: 接入IP地理位置库（如GeoIP2）获取精确客户端位置
2. **持久化**: 添加Redis缓存和数据库支持
3. **安全加固**: 添加HTTPS、签名验证、访问限流
4. **智能学习**: 基于历史数据的机器学习调度
5. **可视化**: 添加Web管理界面和实时监控大屏

## 测试示例

```bash
# 压测工具
ab -n 10000 -c 100 "http://localhost:8080/d?dn=cdn.example.com"

# 观察不同策略效果
go run main.go -strategy round_robin
go run main.go -strategy geolocation
go run main.go -strategy smart_multi_factor
```

## License

MIT
