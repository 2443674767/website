package system

import (
	"FCSoftRealTimeMES/Server/middleware"

	"github.com/gin-gonic/gin"
)

type ApiRouter struct{}

func (s *ApiRouter) InitApiRouter(Router *gin.RouterGroup, RouterPub *gin.RouterGroup) {
	apiRouter := Router.Group("api").Use(middleware.OperationRecord())
	//apiRouterWithoutRecord := Router.Group("api")

	//apiPublicRouterWithoutRecord := Router.Group("api")
	{
		apiRouter.GET("getApiGroups", apiRouterApi.GetApiGroups) // 获取路由组
	}
}
