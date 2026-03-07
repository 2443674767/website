package websocket

import "FCSoftRealTimeMES/Server/service"

type ApiGroup struct {
	WebSocketApi
}

var (
	webSocketService = service.ServiceGroupApp.WebSocketServiceGroup.WebSocketService
)
