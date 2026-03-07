package system

import "github.com/gin-gonic/gin"

type BaseRouter struct{}

func (b *BaseRouter) InitBaseRouter(Router *gin.RouterGroup) (R gin.IRoutes) {
	baseRouter := Router.Group("base")

	{
		baseRouter.POST("login", baseApi.Login)     //登录校验
		baseRouter.POST("captcha", baseApi.Captcha) //获取验证码
	}
	return baseRouter
}
