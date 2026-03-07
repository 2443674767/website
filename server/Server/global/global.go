package global

import (
	"FCSoftRealTimeMES/Server/config"
	"FCSoftRealTimeMES/Server/utils/timer"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/mark3labs/mcp-go/server"
	"github.com/qiniu/qmgo"
	"github.com/redis/go-redis/v9"
	"github.com/songzhibin97/gkit/cache/local_cache"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

var (
	VP                 *viper.Viper
	CONFIG             config.Server
	BlackCache         local_cache.Cache
	LOG                *zap.Logger
	DB                 *gorm.DB
	DBList             map[string]*gorm.DB
	ActiveDBName       *string
	Timer              timer.Timer = timer.NewTimerTask()
	REDIS              redis.UniversalClient
	REDISList          map[string]redis.UniversalClient
	MONGO              *qmgo.QmgoClient
	McpSERVER          *server.MCPServer
	ConcurrencyControl = &singleflight.Group{}
	ROUTERS            gin.RoutesInfo
	WEBSocket          *websocket.Conn
	WEBSocketList      map[string]*websocket.Conn
	WEBSocketMap       sync.Map
)
