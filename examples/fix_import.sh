#!/bin/bash
# 修复client_example.go的import问题

cat > examples/client_example.go << 'EOF'
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// DNSResponse HTTPDNS响应结构
type DNSResponse struct {
	IPs      string `json:"ips"`
	TTL      int    `json:"ttl"`
	ClientIP string `json:"client_ip"`
}

// BatchResolveResponse 批量解析响应
type BatchResolveResponse struct {
	Results  map[string]interface{} `json:"results"`
	ClientIP string                 `json:"client_ip"`
}

func main() {
	serverURL := "http://localhost:8080"

	// 示例1: GET方式单个域名解析
	fmt.Println("=== 示例1: GET方式解析 ===")
	domain := "cdn.example.com"
	resolveURL := fmt.Sprintf("%s/d?dn=%s", serverURL, url.QueryEscape(domain))

	resp, err := http.Get(resolveURL)
	if err != nil {
		fmt.Printf("请求失败: %v\n", err)
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var dnsResp DNSResponse
	json.Unmarshal(body, &dnsResp)

	fmt.Printf("域名: %s\n", domain)
	fmt.Printf("解析结果: %s\n", dnsResp.IPs)
	fmt.Printf("TTL: %d秒\n", dnsResp.TTL)
	fmt.Printf("客户端IP: %s\n\n", dnsResp.ClientIP)

	// 示例2: POST方式解析
	fmt.Println("=== 示例2: POST方式解析 ===")
	data := url.Values{}
	data.Set("dn", "static.example.com")

	resp, err = http.PostForm(serverURL+"/d", data)
	if err != nil {
		fmt.Printf("请求失败: %v\n", err)
		return
	}
	defer resp.Body.Close()

	body, _ = io.ReadAll(resp.Body)
	json.Unmarshal(body, &dnsResp)

	fmt.Printf("解析结果: %s\n\n", dnsResp.IPs)

	// 示例3: 批量解析
	fmt.Println("=== 示例3: 批量解析 ===")
	batchReq := map[string]interface{}{
		"domains": []string{"cdn.example.com", "static.example.com"},
	}
	reqBody, _ := json.Marshal(batchReq)

	resp, err = http.Post(
		serverURL+"/resolve",
		"application/json",
		bytes.NewBuffer(reqBody),
	)
	if err != nil {
		fmt.Printf("请求失败: %v\n", err)
		return
	}
	defer resp.Body.Close()

	body, _ = io.ReadAll(resp.Body)
	var batchResp BatchResolveResponse
	json.Unmarshal(body, &batchResp)

	fmt.Printf("批量解析结果:\n")
	for domain, result := range batchResp.Results {
		fmt.Printf("  %s: %v\n", domain, result)
	}

	// 示例4: 查询节点状态
	fmt.Println("\n=== 示例4: 查询节点状态 ===")
	resp, err = http.Get(serverURL + "/admin/nodes/cdn.example.com")
	if err != nil {
		fmt.Printf("请求失败: %v\n", err)
		return
	}
	defer resp.Body.Close()

	body, _ = io.ReadAll(resp.Body)
	var nodesResp map[string]interface{}
	json.Unmarshal(body, &nodesResp)

	fmt.Printf("节点状态:\n%s\n", string(body))

	// 示例5: 性能测试
	fmt.Println("\n=== 示例5: 性能测试 ===")
	iterations := 100
	start := time.Now()

	for i := 0; i < iterations; i++ {
		http.Get(resolveURL)
	}

	elapsed := time.Since(start)
	qps := float64(iterations) / elapsed.Seconds()

	fmt.Printf("执行次数: %d\n", iterations)
	fmt.Printf("总耗时: %v\n", elapsed)
	fmt.Printf("平均延迟: %v\n", elapsed/time.Duration(iterations))
	fmt.Printf("QPS: %.2f\n", qps)
}
EOF

echo "✅ client_example.go已修复"
