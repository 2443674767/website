package utils

import (
	"FCSoftRealTimeMES/Server/global"
	websocketFC "FCSoftRealTimeMES/Server/model/websocket"
	"net/http"

	"github.com/gorilla/websocket"
)

// Upgrader 正式使用前需要添加规则进行判断
var Upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// 关键修复：允许所有来源的连接
	CheckOrigin: func(r *http.Request) bool {
		// 在生产环境中，您应该检查具体的来源
		// 这里为了测试，允许所有来源
		return true
	},
}

// Broadcast 广播
func Broadcast(message []byte) {
	global.WEBSocketMap.Range(func(key, value any) bool {
		client := value.(*websocketFC.Client)
		client.Send <- message
		return true
	})

}

// SendTo 单发
func SendTo(id string, message []byte) {
	if v, ok := global.WEBSocketMap.Load(id); ok {
		client := v.(*websocketFC.Client)
		client.Send <- message
	}
}
