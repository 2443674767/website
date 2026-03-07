package initialize

import (
	"FCSoftRealTimeMES/Server/config"
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/initialize/internal"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// GormMysql 初始化 Mysql 数据库
func GormMysql() *gorm.DB {
	m := global.CONFIG.Mysql
	return initMysqlDatabase(m)
}

// GormMysqlByConfig 通过传入配置初始化Mysql数据库
func GormMysqlByConfig(m config.Mysql) *gorm.DB {
	return initMysqlDatabase(m)
}

// 初始化Mysql 数据库的辅助函数
func initMysqlDatabase(m config.Mysql) *gorm.DB {
	if m.Dbname == "" {
		return nil
	}

	mysqlConfig := mysql.Config{
		DSN: m.Dsn(),
		// string 类型字段的默认长度
		DefaultStringSize: 191,
		// 根据版本自动配置
		SkipInitializeWithVersion: false,
	}

	if db, err := gorm.Open(mysql.New(mysqlConfig), internal.Gorm.Config(m.Prefix, m.Singular)); err != nil {
		panic(err)
	} else {
		// 创建数据库表时，为所有表添加指定的存储引擎选项
		db.InstanceSet("gorm:table_options", "ENGINE="+m.Engine)
		sqlDB, _ := db.DB()
		// 空闲中的最大连接数
		sqlDB.SetMaxIdleConns(m.MaxIdleConns)
		// 打开数据库的最大连接数
		sqlDB.SetMaxOpenConns(m.MaxOpenConns)
		return db
	}
}
