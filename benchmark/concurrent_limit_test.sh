#!/bin/bash
# 二分查找法确定并发上限

echo "=== 并发上限二分查找测试 ==="
echo "目标: 找到错误率<1%的最大并发数"
echo ""

SERVER="http://localhost:8080"
DOMAIN="cdn.example.com"

# 初始范围
low=100
high=20000
threshold=1  # 错误率阈值1%

find_max_concurrency() {
    local left=$1
    local right=$2
    local best=0

    while [ $left -le $right ]; do
        mid=$(( (left + right) / 2 ))
        echo "测试并发: ${mid}"

        # 执行测试
        result=$(ab -n $((mid * 50)) -c ${mid} "${SERVER}/d?dn=${DOMAIN}" 2>&1)

        # 提取失败请求数
        failed=$(echo "$result" | grep "Failed requests" | awk '{print $3}')
        total=$(echo "$result" | grep "Complete requests" | awk '{print $3}')
        qps=$(echo "$result" | grep "Requests per second" | awk '{print $4}')

        if [ -z "$failed" ]; then
            failed=0
        fi

        # 计算错误率
        if [ $total -gt 0 ]; then
            error_rate=$(echo "scale=2; $failed * 100 / $total" | bc)
        else
            error_rate=100
        fi

        echo "  完成: ${total}, 失败: ${failed}, 错误率: ${error_rate}%, QPS: ${qps}"

        # 判断是否在阈值内
        if (( $(echo "$error_rate < $threshold" | bc -l) )); then
            echo "  ✅ 通过"
            best=$mid
            left=$((mid + 100))
        else
            echo "  ❌ 失败"
            right=$((mid - 100))
        fi

        echo ""
        sleep 2
    done

    echo "=========================================="
    echo "最大并发数: ${best}"
    echo "错误率阈值: ${threshold}%"
    echo "=========================================="
}

find_max_concurrency $low $high
