package websocket

import (
	"github.com/gin-gonic/gin"
)

type WebSocketRouter struct{}

func (webSocket *WebSocketRouter) InitWebSocketRouter(Router *gin.RouterGroup) {
	// 这里需要优化，拒绝此方式（如果增加中间件鉴权，还需要处理模拟登录下池子的请求问题）

	wsRouter := Router.Group("/ws")

	{
		wsRouter.GET("/:id", webSocketApi.WsHandler)
	}

}
