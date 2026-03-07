package main

import (
	"FCSoftRealTimeMES/Server/core"
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/initialize"

	"go.uber.org/zap"
)

func main() {
	initializeSystem()

	core.RunServer()
}

func initializeSystem() {
	global.VP = core.Viper()

	initialize.OtherInit()

	global.LOG = core.Zap()

	zap.ReplaceGlobals(global.LOG)

	global.DB = initialize.Gorm()

	initialize.Timer()

	initialize.DBList()

	initialize.SetupHandlers()

	if global.DB != nil {
		// 初始化表
		initialize.RegisterTables()
	}
}
