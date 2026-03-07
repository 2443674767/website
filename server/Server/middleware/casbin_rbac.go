package middleware

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/model/common/response"
	"FCSoftRealTimeMES/Server/utils"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// CasbinHandler 拦截器
func CasbinHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		waitUse, _ := utils.GetClaims(c)
		//获取请求的path
		path := c.Request.URL.Path
		// 返回去掉前缀的字符串  不包含则返回字符串本身
		obj := strings.TrimPrefix(path, global.CONFIG.System.RouterPrefix)
		// 获取请求方法
		act := c.Request.Method
		// 获取用户的角色
		sub := strconv.Itoa(int(waitUse.AuthorityId))
		// 判断策略是否存在
		e := utils.GetCasbin()

		success, _ := e.Enforce(sub, obj, act)
		if !success {
			response.FailWithDetailed(gin.H{}, "权限不足", c)
			c.Abort()
			return
		}
		c.Next()
	}
}
