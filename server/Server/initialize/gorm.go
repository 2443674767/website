package initialize

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/model/system"
	"os"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func Gorm() *gorm.DB {
	switch global.CONFIG.System.DbType {
	case "mysql":
		global.ActiveDBName = &global.CONFIG.Mysql.Dbname
		// 初始化
		return GormMysql()
	//case "pgsql":
	//	global.ActiveDBName = &global.CONFIG.Pgsql.Dbname
	//return GormPgSql()
	//case "sqlite":
	default:
		global.ActiveDBName = &global.CONFIG.Mysql.Dbname
		return GormMysql()
	}
}

func RegisterTables() {
	db := global.DB
	// 如果表不存在 → 创建表	如果表已存在 → 对比表结构和 model 定义
	err := db.AutoMigrate(
		// 用户请求表
		system.SysApi{},
		// api 的路径是否忽略
		system.SysIgnoreApi{},
		// 用户表
		system.SysUser{},
		// 界面菜单表 包括设备管理、通讯管理等等是否隐藏
		system.SysBaseMenu{},
		// 令牌表
		system.JwtBlacklist{},
	)

	if err != nil {
		global.LOG.Error("Register Tables failed", zap.Error(err))
		os.Exit(0)
	}

	// 数据库迁移
	err = bizModel()

	if err != nil {
		global.LOG.Error("register biz_table failed", zap.Error(err))
		os.Exit(0)
	}
	global.LOG.Info("register table success")
}
