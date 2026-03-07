package utils

import (
	"FCSoftRealTimeMES/Server/global"
	"sync"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"go.uber.org/zap"
)

// 实现一个线程安全的单例模式
var (
	// 单例实例
	syncedCachedEnforcer *casbin.SyncedCachedEnforcer
	// 确保初始化只执行一次
	once sync.Once
)

func GetCasbin() *casbin.SyncedCachedEnforcer {
	once.Do(func() {
		//将 Casbin 权限系统与数据库连接起来
		a, err := gormadapter.NewAdapterByDB(global.DB)
		if err != nil {
			zap.L().Error("适配数据库失败请检查casbin 表引擎是否是InnoDB", zap.Error(err))
			return
		}
		text := `
		[request_definition]
		r = sub, obj, act
		
		[policy_definition]
		p = sub, obj, act
		
		[role_definition]
		g = _, _
		
		[policy_effect]
		e = some(where (p.eft == allow))
		
		[matchers]
		m = r.sub == p.sub && keyMatch2(r.obj,p.obj) && r.act == p.act
		`
		//从字符串创建模型  从字符串变量 text 中解析 Casbin 模型配置
		m, err := model.NewModelFromString(text)
		if err != nil {
			zap.L().Error("字符串加载模型失败！", zap.Error(err))
			return
		}
		//创建带缓存的 Enforcer
		syncedCachedEnforcer, _ := casbin.NewSyncedCachedEnforcer(m, a)
		//设置缓存过期时间 1小时
		syncedCachedEnforcer.SetExpireTime(60 * 60)
		//加载策略数据
		_ = syncedCachedEnforcer.LoadPolicy()
	})
	return syncedCachedEnforcer
}
