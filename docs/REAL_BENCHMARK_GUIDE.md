# HTTPDNS性能实测指南

## ⚠️ 重要声明

**文档中所有性能数据（80,000 QPS等）均为理论预估值，非实测数据！**

实际性能可能与预估有±30%的偏差，具体取决于：
- 硬件配置（CPU型号、内存速度）
- Go版本（1.21+ 推荐）
- 操作系统内核参数
- 网络环境
- 节点配置数量

## 一、环境准备

### 1.1 安装Go环境

```bash
# Ubuntu/Debian
wget https://go.dev/dl/go1.21.5.linux-amd64.tar.gz
sudo tar -C /usr/local -xzf go1.21.5.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
source ~/.bashrc
go version

# macOS
brew install go@1.21

# 验证
go version  # 应显示 go1.21.x
```

### 1.2 安装压测工具

```bash
# Apache Bench（基础）
sudo apt-get install apache2-utils  # Ubuntu
brew install httpd                   # macOS

# wrk（高性能，推荐）
# Ubuntu
sudo apt-get install wrk

# macOS
brew install wrk

# 或从源码编译
git clone https://github.com/wg/wrk.git
cd wrk
make
sudo cp wrk /usr/local/bin/

# 验证
ab -V
wrk --version
```

### 1.3 系统优化（可选但推荐）

```bash
# 增加文件描述符限制
ulimit -n 65535

# 查看当前限制
ulimit -a

# 永久修改 /etc/security/limits.conf
echo "* soft nofile 65535" | sudo tee -a /etc/security/limits.conf
echo "* hard nofile 65535" | sudo tee -a /etc/security/limits.conf

# 优化TCP参数
sudo sysctl -w net.ipv4.tcp_tw_reuse=1
sudo sysctl -w net.core.somaxconn=65535
sudo sysctl -w net.ipv4.tcp_max_syn_backlog=8192
```

## 二、编译运行

### 2.1 编译项目

```bash
cd /data/yiqing.zhao/cdn

# 下载依赖
go mod download

# 编译
go build -o httpdns main.go

# 验证编译成功
ls -lh httpdns
./httpdns --help  # 查看帮助
```

### 2.2 启动服务

```bash
# 生产模式启动
GIN_MODE=release GOMAXPROCS=4 ./httpdns -strategy smart_multi_factor

# 或后台运行
nohup ./httpdns > httpdns.log 2>&1 &

# 查看日志
tail -f httpdns.log

# 验证服务运行
curl http://localhost:8080/health
curl "http://localhost:8080/d?dn=cdn.example.com"
```

## 三、实测步骤

### 3.1 快速验证（1分钟）

```bash
# 基础测试
ab -n 1000 -c 10 "http://localhost:8080/d?dn=cdn.example.com"

# 查看关键指标
# - Requests per second: 实际QPS
# - Time per request: 平均延迟
# - Failed requests: 错误数
```

**预期结果**:
- QPS > 10,000: ✅ 正常
- QPS < 5,000: ⚠️ 可能有问题

### 3.2 阶梯加压测试（10分钟）

```bash
cd benchmark
./full_test.sh
```

**观察指标**:
```
并发10   → QPS: _____ (填写实测值)
并发50   → QPS: _____
并发100  → QPS: _____
并发500  → QPS: _____
并发1000 → QPS: _____
并发2000 → QPS: _____
并发5000 → QPS: _____
```

**关键发现**:
- QPS达到峰值的并发数: _____
- 峰值QPS: _____
- 错误率开始上升的并发数: _____

### 3.3 找到并发上限（15分钟）

```bash
./concurrent_limit_test.sh
```

**记录结果**:
- 最大无错误并发数: _____
- 对应QPS: _____
- CPU占用率: _____
- 内存占用: _____

### 3.4 持续稳定性测试（30分钟）

```bash
# 在峰值QPS的80%持续运行30分钟
ab -t 1800 -c 800 "http://localhost:8080/d?dn=cdn.example.com"
```

**观察**:
- QPS是否稳定
- 错误率是否增长
- 内存是否泄漏
- CPU是否稳定

### 3.5 高性能wrk测试（推荐）

```bash
# 30秒预热
wrk -t4 -c100 -d30s "http://localhost:8080/d?dn=cdn.example.com"

# 记录基准
wrk -t8 -c500 -d60s "http://localhost:8080/d?dn=cdn.example.com"

# 极限测试
wrk -t12 -c1000 -d60s "http://localhost:8080/d?dn=cdn.example.com"
```

## 四、监控指标采集

### 4.1 实时监控CPU/内存

```bash
# 终端1: 运行服务
./httpdns

# 终端2: 监控资源
top -p $(pgrep httpdns)

# 或使用htop（更友好）
htop -p $(pgrep httpdns)

# 记录峰值
最大CPU占用: _____%
最大内存占用: _____MB
```

### 4.2 Prometheus指标

```bash
# 压测时持续采集
while true; do
    curl -s http://localhost:8080/metrics | grep httpdns_requests_total
    sleep 5
done

# 或导出到文件
curl http://localhost:8080/metrics > metrics_snapshot.txt
```

### 4.3 使用pprof性能分析

```bash
# 采集30秒CPU profile
go tool pprof -http=:9999 http://localhost:8080/debug/pprof/profile?seconds=30

# 查看内存分配
go tool pprof http://localhost:8080/debug/pprof/heap

# 分析瓶颈函数
```

## 五、实测报告模板

### 5.1 填写实测数据

```markdown
# HTTPDNS性能实测报告

## 测试环境
- 日期: 2024-XX-XX
- 硬件: __核__G, CPU型号: _____
- 操作系统: _____
- Go版本: _____
- 调度策略: smart_multi_factor
- 节点数: 100

## 实测结果

### 单机性能
| 并发数 | QPS | P99延迟 | CPU占用 | 内存占用 | 错误率 |
|--------|-----|---------|---------|---------|--------|
| 100    |     |         |         |         |        |
| 500    |     |         |         |         |        |
| 1000   |     |         |         |         |        |
| 2000   |     |         |         |         |        |
| 3000   |     |         |         |         |        |

### 关键发现
- **峰值QPS**: _____（预估80,000，偏差__%）
- **最佳并发数**: _____（预估3,000）
- **CPU瓶颈并发**: _____
- **稳定运行QPS**: _____

### 与预估对比
| 指标 | 预估值 | 实测值 | 偏差 |
|------|--------|--------|------|
| 峰值QPS | 80,000 | _____ | ___% |
| 最佳并发 | 3,000 | _____ | ___% |
| CPU占用(峰值) | 70% | ___% | ___% |

### 结论
- [ ] 实测QPS达到预估的80%以上
- [ ] 实测QPS低于预估50%（需优化）
- [ ] 系统稳定，可用于生产
- [ ] 发现性能问题: _____
```

## 六、常见性能问题排查

### 6.1 QPS远低于预期

**可能原因**:
```bash
# 1. 检查Go版本
go version  # 应该是1.21+

# 2. 检查GOMAXPROCS
echo $GOMAXPROCS  # 应该等于CPU核心数

# 3. 检查是否开启了调试模式
# GIN_MODE应该是release

# 4. 检查系统资源限制
ulimit -n  # 应该>=65535

# 5. 查看是否有日志打印
# 大量日志会严重影响性能
```

**解决方案**:
```bash
# 重新启动，关闭所有调试
GIN_MODE=release GOMAXPROCS=4 ./httpdns > /dev/null 2>&1 &
```

### 6.2 高并发时大量错误

**检查**:
```bash
# 1. 文件描述符耗尽
lsof -p $(pgrep httpdns) | wc -l

# 2. 端口耗尽（TIME_WAIT）
netstat -an | grep TIME_WAIT | wc -l

# 3. 内存不足
free -h
```

**解决**:
```bash
# 增加文件描述符
ulimit -n 65535

# 启用TIME_WAIT复用
sudo sysctl -w net.ipv4.tcp_tw_reuse=1
```

### 6.3 性能不稳定

**检查**:
```bash
# 1. 是否有GC压力
GODEBUG=gctrace=1 ./httpdns

# 2. 是否有CPU throttling
dmesg | grep -i throttl

# 3. 是否有磁盘I/O（不应该有）
iotop
```

## 七、性能调优

### 7.1 Go运行时优化

```bash
# 调整GOMAXPROCS（默认等于CPU核心数）
GOMAXPROCS=8 ./httpdns

# 调整GC目标
GOGC=200 ./httpdns  # 减少GC频率

# 组合优化
GIN_MODE=release GOMAXPROCS=8 GOGC=200 ./httpdns
```

### 7.2 选择更快的策略

```bash
# Round Robin策略（最快，预估150k QPS）
./httpdns -strategy round_robin

# 对比测试
ab -n 100000 -c 1000 "http://localhost:8080/d?dn=cdn.example.com"
```

### 7.3 使用优化版调度器

修改 `main.go`:
```go
import "httpdns/scheduler"

// 使用优化版
srv := server.NewServer(scheduler.Strategy("smart_multi_factor"))
// 需要修改server.go支持OptimizedScheduler
```

## 八、提交实测报告

### 8.1 生成性能报告

```bash
# 运行完整测试并保存结果
./benchmark/full_test.sh > performance_report.txt 2>&1

# 添加系统信息
echo "=== System Info ===" >> performance_report.txt
uname -a >> performance_report.txt
cat /proc/cpuinfo | grep "model name" | head -1 >> performance_report.txt
free -h >> performance_report.txt
```

### 8.2 报告检查清单

- [ ] 记录了测试环境（CPU/内存/OS）
- [ ] 记录了Go版本
- [ ] 至少测试了3个不同并发级别
- [ ] 记录了峰值QPS
- [ ] 记录了错误率
- [ ] 记录了CPU/内存占用
- [ ] 对比了预估值和实测值
- [ ] 分析了偏差原因

## 九、快速实测清单

**最少5分钟快速测试**:

```bash
# 1. 启动服务（30秒）
GIN_MODE=release ./httpdns &
sleep 5

# 2. 快速压测（2分钟）
ab -n 50000 -c 500 "http://localhost:8080/d?dn=cdn.example.com"

# 3. 记录关键指标
QPS: _____
P99延迟: _____
错误率: _____

# 4. 结论
如果QPS > 30,000: ✅ 性能合格
如果QPS < 30,000: ⚠️ 需要优化
```

---

**重要**: 请将实测结果反馈，帮助改进预估模型的准确性！
