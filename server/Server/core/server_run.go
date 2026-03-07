package core

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type server interface {
	ListenAndServe() error
	Shutdown(context.Context) error
}

// initServer 启动服务 关闭
func initServer(address string, router *gin.Engine, readTimeout, writeTimeout time.Duration) {
	// 创建服务 配置了服务器的网络地址、请求处理器、以及各种超时和大小限制
	srv := &http.Server{
		Addr:           address,
		Handler:        router,
		ReadTimeout:    readTimeout,  //读取整个请求 最大时间限制
		WriteTimeout:   writeTimeout, //写入响应 最大时间限制
		MaxHeaderBytes: 1 << 20,      //限制客户端发送的请求头（Request Headers）的最大字节数 1 << 20 是位运算，表示 1 左移 20 位=(1MB)
	}

	// 在 goroutine 中启动服务
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("listen: %s\n", err)
			zap.L().Error("server 启动失败", zap.Error(err))
			os.Exit(1)
		}
	}()

	//等待中断信号 关闭服务器
	quit := make(chan os.Signal, 1)
	// kill (无参数) 默认发送 syscall.SIGTERM
	// kill -2 发送 syscall.SIGINT
	// kill -9 发送 syscall.SIGKILL，但是无法被捕获，所以不需要添加
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	zap.L().Info(":关闭WEB服务...")

	// 设置 5 秒 超时时间
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		zap.L().Fatal("WEB Server 关闭异常:", zap.Error(err))
	}
	zap.L().Info("WEB 服务已关闭")

}
