package initialize

import "FCSoftRealTimeMES/Server/global"

func bizModel() error {
	db := global.DB
	// 自动创建缺失表、添加缺失的列、创建索引
	err := db.AutoMigrate()
	if err != nil {
		return err
	}
	return nil
}
