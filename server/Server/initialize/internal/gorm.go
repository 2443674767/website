package internal

import (
	"FCSoftRealTimeMES/Server/config"
	"FCSoftRealTimeMES/Server/global"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

var Gorm = new(_gorm)

type _gorm struct {
}

// Config gorm 自定义配置
func (g *_gorm) Config(prefix string, singular bool) *gorm.Config {
	var general config.GeneralDB
	switch global.CONFIG.System.DbType {
	case "mysql":
		general = global.CONFIG.Mysql.GeneralDB
	//case "sqlite":
	default:
		general = global.CONFIG.Mysql.GeneralDB
	}
	return &gorm.Config{
		// 自定义日志写入器 日志器配置
		Logger: logger.New(NewWriter(general), logger.Config{
			// 慢查询阈值 超过 200 ms 标记为慢查询
			SlowThreshold: 200 * time.Millisecond,
			// 动态获取日志级别
			LogLevel: general.LogLevel(),
			// 启用彩色输出
			Colorful: true,
		}),
		NamingStrategy: schema.NamingStrategy{
			// 为所有表名添加统一前缀
			TablePrefix: prefix,
			// 为 true，表名使用单数形式（默认 GORM 使用复数）
			SingularTable: singular,
		},
		// 在数据库迁移时禁用外键约束
		DisableForeignKeyConstraintWhenMigrating: true,
	}
}
