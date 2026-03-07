package websocket

import "FCSoftRealTimeMES/Server/api"

type RouterGroup struct {
	WebSocketRouter
}

var (
	webSocketApi = api.ApiGroupApp.WebSocketApiGroup.WebSocketApi
)
