# HTTPDNS部署指南

## 环境要求

- Go 1.21+
- Linux/MacOS/Windows
- 8GB+ RAM（生产环境推荐）
- 网络连通性

## 快速部署

### 1. 源码部署

```bash
# 克隆/下载项目
cd /data/yiqing.zhao/cdn

# 安装依赖（如未安装go，请先安装）
go mod download

# 编译
go build -o bin/httpdns main.go

# 运行
./bin/httpdns -addr :8080 -strategy smart_multi_factor
```

### 2. Docker部署

```bash
# 构建镜像
docker build -t httpdns:latest .

# 运行容器
docker run -d \
  --name httpdns \
  -p 8080:8080 \
  -v $(pwd)/config:/root/config \
  httpdns:latest

# 查看日志
docker logs -f httpdns
```

### 3. Docker Compose部署

创建 `docker-compose.yml`:

```yaml
version: '3.8'

services:
  httpdns:
    build: .
    ports:
      - "8080:8080"
    volumes:
      - ./config:/root/config
    restart: unless-stopped
    environment:
      - GIN_MODE=release

  prometheus:
    image: prom/prometheus:latest
    ports:
      - "9090:9090"
    volumes:
      - ./prometheus.yml:/etc/prometheus/prometheus.yml
    command:
      - '--config.file=/etc/prometheus/prometheus.yml'
    restart: unless-stopped

  grafana:
    image: grafana/grafana:latest
    ports:
      - "3000:3000"
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=admin
    restart: unless-stopped
```

运行:
```bash
docker-compose up -d
```

## 配置说明

### 域名配置 (config/domains.json)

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

**字段说明**:
- `name`: 域名
- `ttl`: DNS缓存时间（秒）
- `ip`: 节点IP地址
- `region`: 地理区域
- `isp`: 运营商（电信/联通/移动）
- `weight`: 权重（1-100）
- `latitude/longitude`: 经纬度坐标
- `status`: 初始状态（0=健康）

### 服务配置 (config/config.yaml)

```yaml
server:
  address: ":8080"

scheduler:
  strategy: "smart_multi_factor"

health:
  check_interval: 10s
  timeout: 5s

logging:
  level: "info"
```

## 生产环境部署

### 1. 使用Systemd管理

创建 `/etc/systemd/system/httpdns.service`:

```ini
[Unit]
Description=HTTPDNS Service
After=network.target

[Service]
Type=simple
User=httpdns
WorkingDirectory=/opt/httpdns
ExecStart=/opt/httpdns/bin/httpdns -addr :8080 -config /opt/httpdns/config/domains.json
Restart=always
RestartSec=10s

[Install]
WantedBy=multi-user.target
```

启动服务:
```bash
sudo systemctl daemon-reload
sudo systemctl enable httpdns
sudo systemctl start httpdns
sudo systemctl status httpdns
```

### 2. Nginx反向代理

配置文件 `/etc/nginx/sites-available/httpdns`:

```nginx
upstream httpdns_backend {
    least_conn;
    server 127.0.0.1:8080 max_fails=3 fail_timeout=30s;
    server 127.0.0.1:8081 max_fails=3 fail_timeout=30s;
    server 127.0.0.1:8082 max_fails=3 fail_timeout=30s;
}

server {
    listen 80;
    server_name httpdns.example.com;

    location / {
        proxy_pass http://httpdns_backend;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header Host $host;

        # 限流
        limit_req zone=httpdns_limit burst=100 nodelay;
    }

    location /metrics {
        deny all;  # 仅内网访问
        allow 10.0.0.0/8;
        proxy_pass http://httpdns_backend;
    }
}

# 限流配置
limit_req_zone $binary_remote_addr zone=httpdns_limit:10m rate=1000r/s;
```

### 3. 高可用部署

```
                    ┌─────────────┐
                    │   Keepalived │
                    │    VIP       │
                    └──────┬───────┘
                           │
              ┌────────────┴────────────┐
              │                         │
         ┌────▼────┐               ┌───▼────┐
         │ Nginx 1 │               │Nginx 2 │
         │ Master  │               │ Backup │
         └────┬────┘               └───┬────┘
              │                        │
     ┌────────┴────────────────────────┘
     │
     ├──► HTTPDNS Instance 1 :8080
     ├──► HTTPDNS Instance 2 :8081
     └──► HTTPDNS Instance 3 :8082
```

## 监控配置

### Prometheus配置 (prometheus.yml)

```yaml
global:
  scrape_interval: 15s

scrape_configs:
  - job_name: 'httpdns'
    static_configs:
      - targets: 
        - 'localhost:8080'
        - 'localhost:8081'
        - 'localhost:8082'
```

### Grafana仪表盘

导入监控面板（JSON）:

```json
{
  "dashboard": {
    "title": "HTTPDNS监控",
    "panels": [
      {
        "title": "QPS",
        "targets": [{
          "expr": "rate(httpdns_requests_total[1m])"
        }]
      },
      {
        "title": "请求延迟",
        "targets": [{
          "expr": "histogram_quantile(0.99, httpdns_request_duration_seconds)"
        }]
      },
      {
        "title": "成功率",
        "targets": [{
          "expr": "rate(httpdns_requests_total{status=\"success\"}[5m]) / rate(httpdns_requests_total[5m])"
        }]
      }
    ]
  }
}
```

## 性能优化

### 1. 系统参数优化

```bash
# /etc/sysctl.conf
net.ipv4.tcp_tw_reuse = 1
net.ipv4.tcp_fin_timeout = 30
net.ipv4.tcp_keepalive_time = 1200
net.core.somaxconn = 65535
net.ipv4.tcp_max_syn_backlog = 8192
net.core.netdev_max_backlog = 5000

# 应用配置
sysctl -p
```

### 2. Go运行时优化

```bash
# 设置GOMAXPROCS
export GOMAXPROCS=$(nproc)

# 启用GC优化
export GOGC=100
```

### 3. 文件描述符限制

```bash
# /etc/security/limits.conf
* soft nofile 65535
* hard nofile 65535
```

## 安全加固

### 1. 启用HTTPS

```bash
# 生成证书（Let's Encrypt）
certbot --nginx -d httpdns.example.com

# Nginx HTTPS配置
server {
    listen 443 ssl http2;
    server_name httpdns.example.com;

    ssl_certificate /etc/letsencrypt/live/httpdns.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/httpdns.example.com/privkey.pem;

    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_ciphers HIGH:!aNULL:!MD5;
}
```

### 2. 防火墙配置

```bash
# 仅允许HTTP/HTTPS
iptables -A INPUT -p tcp --dport 80 -j ACCEPT
iptables -A INPUT -p tcp --dport 443 -j ACCEPT
iptables -A INPUT -p tcp --dport 8080 -j DROP  # 禁止直接访问
```

### 3. 限流配置

在应用层添加中间件或使用Nginx limit_req。

## 故障排查

### 常见问题

1. **端口被占用**
```bash
# 查看端口占用
lsof -i :8080
netstat -tlnp | grep 8080

# 更换端口
./httpdns -addr :9090
```

2. **健康检测失败**
```bash
# 检查节点连通性
curl -v http://1.2.3.4/health
telnet 1.2.3.4 80

# 查看日志
tail -f /var/log/httpdns/httpdns.log
```

3. **性能问题**
```bash
# 查看CPU/内存占用
top -p $(pgrep httpdns)

# Go pprof分析
go tool pprof http://localhost:8080/debug/pprof/profile
```

## 备份与恢复

### 配置备份

```bash
# 每日备份
0 2 * * * tar czf /backup/httpdns-$(date +\%Y\%m\%d).tar.gz /opt/httpdns/config/
```

### 恢复

```bash
tar xzf /backup/httpdns-20240101.tar.gz -C /opt/httpdns/
systemctl restart httpdns
```

## 升级指南

### 滚动升级

```bash
# 1. 逐个停止实例
systemctl stop httpdns@8080

# 2. 替换二进制
cp new/httpdns /opt/httpdns/bin/

# 3. 启动新版本
systemctl start httpdns@8080

# 4. 验证
curl http://localhost:8080/health

# 5. 重复2-4直到所有实例升级完成
```

## 运维脚本

### 健康检查脚本

```bash
#!/bin/bash
# health_check.sh

URL="http://localhost:8080/health"
MAX_RETRY=3

for i in $(seq 1 $MAX_RETRY); do
    if curl -sf $URL > /dev/null; then
        echo "OK"
        exit 0
    fi
    sleep 2
done

echo "FAILED"
exit 1
```

### 自动重启脚本

```bash
#!/bin/bash
# auto_restart.sh

if ! ./health_check.sh; then
    echo "Service unhealthy, restarting..."
    systemctl restart httpdns
    sleep 5
    if ./health_check.sh; then
        echo "Service recovered"
    else
        echo "CRITICAL: Service failed to recover"
        # 发送告警
    fi
fi
```

## 联系支持

遇到问题请查看:
- GitHub Issues
- 文档: docs/ARCHITECTURE.md
- 示例: examples/
