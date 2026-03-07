package websocket

import (
	"github.com/gin-gonic/gin"
)

type WebSocketApi struct{}

// WsHandler func (websocket *WebSocketApi) WsHandler(Router *gin.RouterGroup) {
func (websocket *WebSocketApi) WsHandler(c *gin.Context) {
	//var c *gin.Context
	id := c.Param("id")
	//webSocketService := webSocketService.WebSocketServiceInit(c.Writer, c.Request, id)

	err := webSocketService.WebSocketServiceInit(c.Writer, c.Request, id)

	if err != nil {
		return
	}

	//response.OKWithData(gin.H{
	//	"id": id,
	//}, c)
}
