package service

import (
	"FCSoftRealTimeMES/Server/service/system"
	"FCSoftRealTimeMES/Server/service/websocket"
)

var ServiceGroupApp = new(ServiceGroup)

type ServiceGroup struct {
	SystemServiceGroup    system.ServiceGroup
	WebSocketServiceGroup websocket.ServiceGroup
}
