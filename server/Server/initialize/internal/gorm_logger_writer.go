package internal

import (
	"FCSoftRealTimeMES/Server/config"
	"FCSoftRealTimeMES/Server/global"
	"fmt"

	"gorm.io/gorm/logger"
)

type Writer struct {
	config config.GeneralDB
	writer logger.Writer
}

func NewWriter(config config.GeneralDB) *Writer {
	return &Writer{config: config}
}

// Printf 格式化打印日志
func (c *Writer) Printf(message string, data ...any) {
	// 输出到控制台
	fmt.Printf(message, data...)

	// 开启zap时打印日志记录
	if c.config.LogZap {
		switch c.config.LogLevel() {
		case logger.Silent:
			global.LOG.Debug(fmt.Sprintf(message, data...))
		case logger.Error:
			global.LOG.Error(fmt.Sprintf(message, data...))
		case logger.Warn:
			global.LOG.Warn(fmt.Sprintf(message, data...))
		case logger.Info:
			global.LOG.Info(fmt.Sprintf(message, data...))
		default:
			global.LOG.Info(fmt.Sprintf(message, data...))
		}
		return
	}
}
