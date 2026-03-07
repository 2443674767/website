package router

import (
	"FCSoftRealTimeMES/Server/router/system"
	"FCSoftRealTimeMES/Server/router/websocket"
)

var RouterGroupApp = new(RouterGroup)

type RouterGroup struct {
	System system.RouterGroup
	//Example example.RouterGroup
	WebSocket websocket.RouterGroup
}
