package main

import (
	"context"
	"flag"
	// "httpdns/middleware"
	"httpdns/scheduler"
	"httpdns/server"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", ":8080", "服务器监听地址")
	strategy := flag.String("strategy", "smart_multi_factor", "调度策略")
	configFile := flag.String("config", "config/domains.json", "域名配置文件")
	flag.Parse()

	log.Printf("启动HTTPDNS服务器...")
	log.Printf("监听地址: %s", *addr)
	log.Printf("调度策略: %s", *strategy)

	srv := server.NewServer(scheduler.Strategy(*strategy))

	// 加载初始配置
	if err := loadConfig(srv, *configFile); err != nil {
		log.Fatalf("加载域名配置失败: %v", err)
	}

	// SIGHUP 热加载配置
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGHUP)
		for range ch {
			log.Printf("收到 SIGHUP，重新加载配置: %s", *configFile)
			if err := loadConfig(srv, *configFile); err != nil {
				log.Printf("热加载失败（保留旧配置）: %v", err)
			} else {
				log.Printf("配置热加载成功")
			}
		}
	}()

	// 优雅关闭：捕获 SIGINT/SIGTERM
	httpSrv := &http.Server{
		Addr:    *addr,
		Handler: srv.GetRouter(),
	}

	go func() {
		log.Printf("HTTPDNS服务器启动在 %s", *addr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("服务器启动失败: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("正在优雅关闭服务器...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := httpSrv.Shutdown(ctx); err != nil {
		log.Printf("强制关闭: %v", err)
	} else {
		log.Println("服务器已优雅关闭")
	}
}

func loadConfig(srv *server.Server, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return srv.LoadDomains(data)
}
