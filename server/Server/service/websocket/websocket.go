package websocket

import (
	"FCSoftRealTimeMES/Server/global"
	websocketFC "FCSoftRealTimeMES/Server/model/websocket"
	"FCSoftRealTimeMES/Server/utils"
	"net/http"

	"github.com/gorilla/websocket"
)

type WebSocketService struct{}

func (webSocketService *WebSocketService) WebSocketServiceInit(w http.ResponseWriter, r *http.Request, id string) (err error) {
	conn, err := utils.Upgrader.Upgrade(w, r, nil)
	if err != nil {
		global.LOG.Error(err.Error())
		return err
	}

	client := &websocketFC.Client{
		ID:   id,
		Conn: conn,
		Send: make(chan []byte, 256),
	}

	global.WEBSocketMap.Store(id, client)

	go readPump(client)

	go writePump(client)

	return
}

func readPump(client *websocketFC.Client) {
	defer func() {
		global.WEBSocketMap.Delete(client.ID)
		client.Conn.Close()
	}()
	for {
		_, message, err := client.Conn.ReadMessage()
		if err != nil {
			global.LOG.Error(err.Error())
			break
		}
		// 处理
		//fmt.Println(string(message))
		global.LOG.Info(string(message))
		//global.LOG.Debug(string(message))
		utils.SendTo(client.ID, message)
	}
}

func writePump(client *websocketFC.Client) {
	for msg := range client.Send {
		client.Conn.WriteMessage(websocket.TextMessage, msg)
	}
}
