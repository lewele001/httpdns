#!/bin/bash

echo "=========================================="
echo "  HTTPDNS并发压力测试套件"
echo "=========================================="
echo ""

SERVER="http://localhost:8080"
DOMAIN="cdn.example.com"

# 检查服务是否运行
if ! curl -sf "${SERVER}/health" > /dev/null 2>&1; then
    echo "❌ 错误: HTTPDNS服务未运行"
    echo "请先启动: ./httpdns"
    exit 1
fi

echo "✅ 服务检测: OK"
echo ""

# 1. 基准测试 - 逐步增加并发
echo "=== 阶梯式并发测试 ==="
echo ""

for concurrency in 10 50 100 200 500 1000 2000 5000; do
    echo "📊 并发数: ${concurrency}"
    ab -n $((concurrency * 100)) -c ${concurrency} "${SERVER}/d?dn=${DOMAIN}" 2>&1 | grep -E "Requests per second|Time per request|Failed requests"
    echo ""
    sleep 2
done

# 2. 持续高并发测试
echo ""
echo "=== 持续高并发稳定性测试 ==="
echo "并发1000, 持续60秒"
echo ""

ab -t 60 -c 1000 "${SERVER}/d?dn=${DOMAIN}" 2>&1 | tee /tmp/httpdns_sustained.log | grep -E "Requests per second|Time per request|Failed requests|Complete requests"

# 3. 极限压测
echo ""
echo "=== 极限并发测试 ==="
echo "并发5000, 总请求100,000"
echo ""

ab -n 100000 -c 5000 "${SERVER}/d?dn=${DOMAIN}" 2>&1 | tee /tmp/httpdns_extreme.log | grep -E "Requests per second|Time per request|Failed requests|Complete requests"

# 4. 分析结果
echo ""
echo "=========================================="
echo "  测试总结"
echo "=========================================="

# 提取关键指标
sustained_qps=$(grep "Requests per second" /tmp/httpdns_sustained.log | awk '{print $4}')
extreme_qps=$(grep "Requests per second" /tmp/httpdns_extreme.log | awk '{print $4}')

echo "持续测试QPS: ${sustained_qps}"
echo "极限测试QPS: ${extreme_qps}"
echo ""
echo "详细日志:"
echo "  - 持续测试: /tmp/httpdns_sustained.log"
echo "  - 极限测试: /tmp/httpdns_extreme.log"
echo ""

# 性能建议
echo "=========================================="
echo "  性能评估"
echo "=========================================="

if (( $(echo "$sustained_qps > 50000" | bc -l) )); then
    echo "✅ 优秀: QPS超过50,000，性能表现卓越"
elif (( $(echo "$sustained_qps > 30000" | bc -l) )); then
    echo "✅ 良好: QPS在30,000-50,000，满足大多数场景"
elif (( $(echo "$sustained_qps > 10000" | bc -l) )); then
    echo "⚠️  一般: QPS在10,000-30,000，可优化"
else
    echo "❌ 较低: QPS低于10,000，需要优化"
fi
