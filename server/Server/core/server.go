package core

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/initialize"
	"FCSoftRealTimeMES/Server/service/system"
	"fmt"
	"time"

	"go.uber.org/zap"
)

func RunServer() {
	// 判断是否启用 Redis
	if global.CONFIG.System.UseRedis {
		// 初始化
		initialize.Redis()
		// 多点登陆 初始化 Redis 列表
		if global.CONFIG.System.UseMultipoint {
			initialize.RedisList()
		}
	}
	// 判断是否启用 MongoDB
	if global.CONFIG.System.UseMongo {
		// 初始化
		err := initialize.Mongo.Initialization()
		if err != nil {
			zap.L().Error(fmt.Sprintf("%+v", err))
		}
	}
	// 是否使用 WebSocket
	if global.CONFIG.System.UseWebsocket {
		initialize.WebSocket()
		// 连接多个
		if global.CONFIG.Websocket.UseCluster {
			initialize.WebSocketList()
		}
	}
	// 加载JWT 数据到内存
	if global.DB != nil {
		system.LoadAll()
	}
	// 初始化路由
	Router := initialize.Routers()

	// 端口
	address := fmt.Sprintf(":%d", global.CONFIG.System.Addr)

	fmt.Printf("YuanZhang beta版 \n")

	initServer(address, Router, 10*time.Minute, 10*time.Minute)
}
