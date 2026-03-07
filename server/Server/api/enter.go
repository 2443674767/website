package api

import (
	"FCSoftRealTimeMES/Server/api/system"
	"FCSoftRealTimeMES/Server/api/websocket"
)

var ApiGroupApp = new(ApiGroup)

type ApiGroup struct {
	SystemApiGroup system.ApiGroup
	//ExampleApiGroup example.ApiGroup
	WebSocketApiGroup websocket.ApiGroup
}
