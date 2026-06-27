# 水平扩展教程

本文从**单机单进程**出发，一步步扩展到**多机 K8s 自动伸缩**。每个阶段都有完整的操作命令和验证方法。

---

## 目录

1. [为什么这个架构可以水平扩展](#1-为什么可以水平扩展)
2. [阶段一：单机热加载（无需重启）](#2-阶段一单机热加载)
3. [阶段二：单机多进程（Nginx + 3 实例）](#3-阶段二单机多进程)
4. [阶段三：多机集群（Docker Compose）](#4-阶段三多机集群)
5. [阶段五：多机集群配置同步问题](#5-阶段四配置同步问题)
6. [阶段五：Kubernetes 自动伸缩](#6-阶段五kubernetes-自动伸缩)
7. [扩展后的配置更新流程](#7-扩展后的配置更新流程)
8. [容量规划速查表](#8-容量规划速查表)
9. [常见问题](#9-常见问题)

---

## 1. 为什么可以水平扩展

水平扩展的前提是服务**无状态**。检查当前架构：

| 组件 | 有无状态 | 说明 |
|------|---------|------|
| DNS 解析逻辑 | **无状态** | 纯计算，每次请求独立 |
| 域名配置 (domains map) | **有状态** | 存在内存里，各实例独立 |
| 健康检测结果 | **有状态** | 存在内存里，各实例独立 |
| Prometheus 指标 | 无状态 | Prometheus 自己聚合 |

**结论**：域名配置和健康状态需要解决多实例共享问题。
解决方案：配置来自**文件/Redis**（不依赖某个实例的内存），健康状态由**每个实例独立检测**（无需共享，结果一致）。

```
单实例内存                多实例共享配置
┌────────────┐            ┌────────────┐
│  domains   │   改为 →   │  Redis /   │
│  (in-mem)  │            │  文件挂载  │
└────────────┘            └────────────┘
```

---

## 2. 阶段一：单机热加载

**场景**：只有一台服务器，修改域名配置不停服。

### 操作步骤

```bash
# 1. 编译
go build -o httpdns main.go

# 2. 启动
GIN_MODE=release ./httpdns -config config/domains.json &
PID=$!
echo "PID: $PID"

# 3. 修改配置（添加新节点）
vim config/domains.json

# 4. 热加载：发送 SIGHUP，不中断任何在途请求
kill -HUP $PID

# 5. 验证（日志会打印"配置热加载成功"）
curl http://localhost:8080/admin/domains
```

### 实现原理

`main.go` 中监听 `SIGHUP` 信号，收到后重新读取文件并调用 `LoadDomains`：

```go
signal.Notify(ch, syscall.SIGHUP)
for range ch {
    loadConfig(srv, configFile)  // 原子替换内存中的 domains map
}
```

`LoadDomains` 内部持写锁，替换期间读请求会等锁，整个替换过程通常 < 1ms，对用户无感知。

### 验证热加载不中断服务

```bash
# 终端 1：持续压测
ab -t 60 -c 50 "http://localhost:8080/d?dn=cdn.example.com"

# 终端 2：期间发送热加载
kill -HUP $(pgrep httpdns)

# 观察压测结果：Failed requests 应为 0
```

---

## 3. 阶段二：单机多进程

**场景**：单机 CPU 利用率接近瓶颈，用多进程压榨多核。

### 架构

```
                 ┌─────────────────────────────┐
                 │         本机 (8 核)          │
                 │                             │
  客户端 ──────► │  Nginx :80  ──► :8081 进程1 │
                 │              ├─► :8082 进程2 │
                 │              └─► :8083 进程3 │
                 └─────────────────────────────┘
```

### 操作步骤

```bash
# 1. 启动 3 个进程，每个绑定 2 个核
GOMAXPROCS=2 GIN_MODE=release ./httpdns -addr :8081 &
GOMAXPROCS=2 GIN_MODE=release ./httpdns -addr :8082 &
GOMAXPROCS=2 GIN_MODE=release ./httpdns -addr :8083 &

# 2. 安装 Nginx
sudo apt-get install nginx

# 3. 写 upstream 配置（见下方）
sudo tee /etc/nginx/conf.d/httpdns.conf << 'EOF'
upstream httpdns_backend {
    least_conn;
    server 127.0.0.1:8081 max_fails=3 fail_timeout=10s;
    server 127.0.0.1:8082 max_fails=3 fail_timeout=10s;
    server 127.0.0.1:8083 max_fails=3 fail_timeout=10s;
    keepalive 64;
}
server {
    listen 80;
    location /d {
        proxy_pass         http://httpdns_backend;
        proxy_http_version 1.1;
        proxy_set_header   Connection     "";
        proxy_set_header   X-Real-IP      $remote_addr;
        proxy_next_upstream error timeout http_502 http_503;
    }
    location /health { proxy_pass http://httpdns_backend; }
}
EOF

sudo nginx -t && sudo nginx -s reload

# 4. 验证 Nginx 正确转发
curl http://localhost/health
curl "http://localhost/d?dn=cdn.example.com"

# 5. 热加载所有进程
kill -HUP $(pgrep -f "httpdns -addr :808")
```

### 单机进程数建议

| 机器 CPU 核数 | 进程数 | 每进程 GOMAXPROCS |
|-------------|--------|-----------------|
| 4 核 | 2 | 2 |
| 8 核 | 3-4 | 2 |
| 16 核 | 4-6 | 3 |
| 32 核 | 8 | 4 |

> 进程数不是越多越好，过多会增加 Nginx 上下文切换和连接数开销。

---

## 4. 阶段三：多机集群（Docker Compose）

**场景**：需要多台机器，同时需要监控、Redis 配置同步。

### 目录结构

```
deploy/
├── docker-compose.yml        ← 编排文件
├── nginx/nginx.conf          ← 负载均衡配置
├── prometheus/prometheus.yml ← 监控配置
└── grafana/datasources/      ← 数据源配置
```

### 操作步骤

```bash
cd deploy/

# 1. 构建镜像（在项目根目录）
docker build -t httpdns:latest ..

# 2. 启动所有服务
docker compose up -d

# 3. 查看状态
docker compose ps
# 应看到 7 个服务全部 healthy：
# nginx, httpdns1, httpdns2, httpdns3, redis, prometheus, grafana

# 4. 验证解析
curl "http://localhost/d?dn=cdn.example.com"

# 5. 访问监控
# Grafana:    http://localhost:3000  (admin / httpdns123)
# Prometheus: http://localhost:9090
```

### 验证负载均衡效果

```bash
# 查看各实例各自处理了多少请求
curl -s http://localhost/metrics | grep httpdns_requests_total
# 三个实例的计数器应该接近均匀

# 或者通过 Prometheus 查询
# sum by (instance) (rate(httpdns_requests_total[1m]))
```

### 动态扩缩容

```bash
# 扩容到 5 个实例
docker compose up -d --scale httpdns1=1 --scale httpdns2=1 --scale httpdns3=1

# 注意：Compose 的 scale 不能修改静态容器名，要扩容需改 compose 文件
# 或改用下面的 Swarm / K8s 方案
```

---

## 5. 阶段四：配置同步问题

### 问题描述

多实例部署后，调用 `/admin/domain` 只会写入**单个实例的内存**，其他实例看不到。

```
客户端 POST /admin/domain
    │
    ▼
Nginx → httpdns1 ← 写入成功
        httpdns2 ← 完全不知道
        httpdns3 ← 完全不知道
```

### 解决方案 A：文件 + SIGHUP（推荐，简单）

```bash
# 1. 修改所有机器上的 config/domains.json（用 Ansible 或配置管理工具）
ansible all -m copy -a "src=config/domains.json dest=/opt/httpdns/config/domains.json"

# 2. 对所有实例发送热加载信号
ansible all -m shell -a "kill -HUP \$(pgrep httpdns)"

# 3. 验证
ansible all -m shell -a "curl -s http://localhost:8080/admin/domains"
```

**优点**：简单，无外部依赖  
**缺点**：需要配置管理工具，不够实时

### 解决方案 B：Redis Pub/Sub（推荐，自动同步）

代码已在 `store/store.go` 中实现，接入方式：

```go
// main.go 修改
redisClient := store.NewGoRedisClient("redis:6379", "", 0)
domainStore := store.NewRedisStore(redisClient, 24*time.Hour)

// 注册配置变更回调
domainStore.OnChange(func(domains []*types.Domain) {
    srv.ReloadDomains(domains)  // 原子替换内存配置
})

// 启动 Pub/Sub 监听
go domainStore.WatchChanges(context.Background())
```

**工作流程**：

```
管理员调用 POST /admin/domain
    │
    ▼
httpdns1.handleAddDomain
    ├─ 写入自己的内存 map
    └─ 调用 store.Save() → Redis SET + PUBLISH

Redis Pub/Sub 广播
    ├─ httpdns2 收到消息 → 从 Redis GET → 更新内存
    └─ httpdns3 收到消息 → 从 Redis GET → 更新内存
```

**同步延迟**：< 50ms（Redis Pub/Sub 延迟）

### 解决方案 C：所有写操作走 Redis（最终一致）

直接修改 `/admin/domain` 接口，写操作只写 Redis，不写内存；读操作优先读内存缓存，缓存 TTL 内到期自动从 Redis 刷新。这是最健壮的方案，适合大规模部署。

---

## 6. 阶段五：Kubernetes 自动伸缩

**场景**：需要根据流量自动扩缩容，最省人力。

### 部署文件结构

```
deploy/k8s/
├── namespace.yaml    ← 命名空间
├── configmap.yaml    ← 域名配置
├── deployment.yaml   ← 部署（3 副本起）
├── service.yaml      ← 内部服务 + 外部暴露
└── hpa.yaml          ← 水平自动伸缩（3-20 副本）
```

### 操作步骤

```bash
# 0. 前置：需要一个 K8s 集群（本地用 minikube 或 kind）
minikube start --cpus=4 --memory=8g

# 1. 构建镜像并推送（或加载到 minikube）
docker build -t httpdns:latest .
minikube image load httpdns:latest

# 2. 部署
kubectl apply -f deploy/k8s/namespace.yaml
kubectl apply -f deploy/k8s/configmap.yaml
kubectl apply -f deploy/k8s/deployment.yaml
kubectl apply -f deploy/k8s/service.yaml
kubectl apply -f deploy/k8s/hpa.yaml

# 3. 查看状态
kubectl -n httpdns get pods -o wide
# NAME                       READY   STATUS    NODE
# httpdns-xxxx-aaaa          1/1     Running   node1
# httpdns-xxxx-bbbb          1/1     Running   node2   ← 不同节点
# httpdns-xxxx-cccc          1/1     Running   node3

kubectl -n httpdns get hpa
# NAME           MINPODS   MAXPODS   REPLICAS   CPU
# httpdns-hpa    3         20        3          12%

# 4. 访问服务
kubectl -n httpdns port-forward svc/httpdns 8080:80
curl "http://localhost:8080/d?dn=cdn.example.com"
```

### 更新域名配置（K8s 方式）

```bash
# 方法1：编辑 ConfigMap，再发 SIGHUP 给所有 Pod
kubectl -n httpdns edit configmap httpdns-config
# 修改 domains.json 内容后保存

# 对所有 Pod 发 SIGHUP
kubectl -n httpdns get pods -l app=httpdns -o name | \
  xargs -I{} kubectl -n httpdns exec {} -- kill -HUP 1

# 方法2：触发滚动重启（会逐个替换 Pod，无中断）
kubectl -n httpdns rollout restart deployment/httpdns

# 验证滚动更新进度
kubectl -n httpdns rollout status deployment/httpdns
```

### HPA 扩缩容行为说明

```yaml
# deploy/k8s/hpa.yaml 关键配置说明
scaleUp:
  stabilizationWindowSeconds: 30   # CPU 持续高 30s 才扩容，防抖动
  policies:
    - type: Pods
      value: 2                      # 每次最多加 2 个 Pod
      periodSeconds: 60             # 每 60s 最多触发一次

scaleDown:
  stabilizationWindowSeconds: 300  # 稳定低负载 5 分钟才缩，防流量抖动
  policies:
    - type: Pods
      value: 1
      periodSeconds: 120
```

### 滚动升级（零停机发布）

```bash
# 1. 构建新版本镜像
docker build -t httpdns:v2 .
docker push registry.example.com/httpdns:v2

# 2. 更新 Deployment 镜像
kubectl -n httpdns set image deployment/httpdns httpdns=httpdns:v2

# 3. 观察滚动过程
# maxUnavailable=0 保证始终有 3 个 Pod 在服务
kubectl -n httpdns rollout status deployment/httpdns

# 4. 如果新版本有问题，一键回滚
kubectl -n httpdns rollout undo deployment/httpdns
```

---

## 7. 扩展后的配置更新流程

选定方案后，日常更新域名配置的操作路径：

### 方案 A（文件 + SIGHUP）

```
1. 更新 config/domains.json
2. kill -HUP <all pids>     ← 或 ansible 批量
3. curl /admin/domains 验证
```

### 方案 B（Redis 自动同步）

```
1. curl -X POST /admin/domain -d '{"name":"...","nodes":[...]}'
   发给任意一个实例即可
2. Redis Pub/Sub 在 50ms 内推送给其他实例
3. 无需额外操作
```

### 方案 C（K8s ConfigMap）

```
1. kubectl edit configmap httpdns-config
2. kubectl rollout restart deployment/httpdns
   （或 kill -HUP 1 给所有 Pod）
3. kubectl rollout status 确认完成
```

---

## 8. 容量规划速查表

基于**智能多因子策略、100 节点、4 核 8G 单机**的预估（⚠️ 仍需实测验证）：

| 日活用户数 | 峰值 QPS | 推荐实例数 | 总 QPS 能力 |
|-----------|---------|----------|-----------|
| < 10 万 | < 2,000 | 1 台 | 80,000 |
| 10-100 万 | < 20,000 | 3 台 | 240,000 |
| 100-500 万 | < 100,000 | 5 台 | 400,000 |
| > 500 万 | > 100,000 | 10 台 + K8s HPA | 弹性无上限 |

**峰值 QPS 估算公式**：
```
峰值 QPS ≈ 日活 × 平均每人每天解析次数(约10-30次) × 峰值系数(3-5倍) / 86400
```

---

## 9. 常见问题

### Q1：实例之间健康检测结果不一样，正常吗？

正常。每个实例独立探测 CDN 节点，受网络路径影响，结果可能略有差异。这种设计是故意的——让每个实例"看"最近的路由，而不是信任别人的结果。

### Q2：Nginx 判断后端宕机的时间有多长？

由 `max_fails=3 fail_timeout=10s` 控制：10 秒内失败 3 次，将该后端标记为不可用，10 秒后自动重试。最差情况：用户遭遇 3 次失败（每次 2s 超时）= 约 6 秒异常窗口。

调整为更敏感的检测：
```nginx
server httpdns1:8080 max_fails=1 fail_timeout=5s;
```

### Q3：K8s HPA 扩容慢，流量来不及处理怎么办？

两个调整方向：
1. 缩短 `stabilizationWindowSeconds`（扩容方向）从 30s 降到 0s
2. 预热：在日常低峰期保持足够的副本数（调高 `minReplicas`）

### Q4：多实例的 Prometheus 指标怎么聚合？

Prometheus 通过 `instance` 标签区分实例，聚合用 `sum()`：

```promql
# 集群总 QPS
sum(rate(httpdns_requests_total[1m]))

# 按实例分解
sum by (instance) (rate(httpdns_requests_total[1m]))

# P99 延迟（集群整体）
histogram_quantile(0.99, sum by (le) (rate(httpdns_request_duration_seconds_bucket[5m])))
```

### Q5：配置更新期间会丢请求吗？

`LoadDomains` 使用写锁，更新是原子的：

```go
func (s *Server) LoadDomains(data []byte) error {
    // ...解析 JSON...
    s.mu.Lock()         // 写锁
    defer s.mu.Unlock()
    // 替换整个 map，已有读请求等锁释放后继续用新 map
    for i := range domains {
        s.domains[domains[i].Name] = &domains[i]
    }
    return nil
}
```

正在处理中的请求持有读锁，等写锁释放后返回旧配置的结果（不会丢失）；新请求则拿到新配置。**不会丢请求**。
