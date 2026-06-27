#!/bin/bash
# wrk高性能压测脚本（需要先安装wrk）

echo "=== wrk高性能压测 ==="
echo ""

SERVER="http://localhost:8080"

# 检查wrk是否安装
if ! command -v wrk &> /dev/null; then
    echo "❌ wrk未安装"
    echo "安装方法:"
    echo "  Ubuntu: sudo apt-get install wrk"
    echo "  macOS: brew install wrk"
    echo "  或从源码编译: https://github.com/wg/wrk"
    exit 1
fi

echo "测试1: 中等负载 (100并发, 30秒)"
wrk -t4 -c100 -d30s "${SERVER}/d?dn=cdn.example.com"

echo ""
echo "测试2: 高负载 (500并发, 30秒)"
wrk -t8 -c500 -d30s "${SERVER}/d?dn=cdn.example.com"

echo ""
echo "测试3: 极限负载 (1000并发, 60秒)"
wrk -t12 -c1000 -d60s "${SERVER}/d?dn=cdn.example.com"

echo ""
echo "测试4: 超高并发 (5000并发, 30秒)"
wrk -t16 -c5000 -d30s "${SERVER}/d?dn=cdn.example.com"
