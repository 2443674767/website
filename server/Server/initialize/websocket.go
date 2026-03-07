package initialize

import (
	"FCSoftRealTimeMES/Server/config"
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/utils"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func initWebSocketServer(webSocket config.WebSocket) (*websocket.Conn, error) {
	var c gin.Context
	conn, err := utils.Upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		global.LOG.Error(err.Error())
		return nil, err
	}
	return conn, nil
}

func WebSocket() {
	webSocketServer, err := initWebSocketServer(global.CONFIG.Websocket)
	if err != nil {
		panic(err)
	}
	global.WEBSocket = webSocketServer
}

func WebSocketList() {
	webSocketServerMap := make(map[string]*websocket.Conn)
	for _, webSocketCfg := range global.CONFIG.WebsocketList {
		server, err := initWebSocketServer(webSocketCfg)
		if err != nil {
			panic(err)
		}
		webSocketServerMap[webSocketCfg.Name] = server
	}
	global.WEBSocketList = webSocketServerMap
}
