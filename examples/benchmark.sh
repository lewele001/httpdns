#!/bin/bash

echo "=== HTTPDNS智能调度系统压测 ==="
echo ""

# 检查ab工具
if ! command -v ab &> /dev/null; then
    echo "错误: 未安装Apache Bench (ab)工具"
    echo "安装方法: sudo apt-get install apache2-utils"
    exit 1
fi

SERVER="http://localhost:8080"
DOMAIN="cdn.example.com"

echo "1. 基础性能测试 (1000请求, 并发10)"
ab -n 1000 -c 10 "${SERVER}/d?dn=${DOMAIN}"

echo ""
echo "2. 高并发测试 (10000请求, 并发100)"
ab -n 10000 -c 100 "${SERVER}/d?dn=${DOMAIN}"

echo ""
echo "3. 极限压测 (50000请求, 并发500)"
ab -n 50000 -c 500 "${SERVER}/d?dn=${DOMAIN}"

echo ""
echo "4. 长时间稳定性测试 (100000请求, 并发200)"
ab -n 100000 -c 200 "${SERVER}/d?dn=${DOMAIN}"

echo ""
echo "=== 压测完成 ==="
