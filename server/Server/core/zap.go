package core

import (
	"FCSoftRealTimeMES/Server/core/internal"
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/utils"
	"fmt"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Zap 获取 zap.Logger
func Zap() (logger *zap.Logger) {
	//日志目录  Director文件夹   是否存在
	if ok, _ := utils.PathExists(global.CONFIG.Zap.Director); !ok {
		fmt.Printf("create %v directory\n", global.CONFIG.Zap.Director)
		//创建  值为 0777
		_ = os.Mkdir(global.CONFIG.Zap.Director, os.ModePerm)
	}
	//levels通道 存储的是当前日志级别及其以上的
	levels := global.CONFIG.Zap.Levels()

	length := len(levels)

	//zapcore.Core 是 Zap 日志库的核心接口，定义了日志记录的基本行为。
	cores := make([]zapcore.Core, 0, length)
	for i := 0; i < length; i++ {
		core := internal.NewZapCore(levels[i])
		cores = append(cores, core)
	}

	//// 创建一个新的 zap 日志器，使用多个核心（cores）进行组合输出
	logger = zap.New(zapcore.NewTee(cores...))
	// 检查配置中是否显示行号
	if global.CONFIG.Zap.ShowLine {
		// 如果配置要求显示行号，为日志器添加调用者信息（文件名和行号）
		// AddCaller configures the Logger to annotate each message with the filename,
		// line number, and function name of zap's caller. See also WithCaller.
		logger = logger.WithOptions(zap.AddCaller())
	}
	return logger
}
