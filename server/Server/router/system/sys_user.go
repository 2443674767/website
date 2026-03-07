package system

import (
	"github.com/gin-gonic/gin"
)

type UserRouter struct{}

func (user *UserRouter) InitUserRouter(Router *gin.RouterGroup) {
	//userRouter := Router.Group("user").Use(middleware.OperationRecord())

	{
		//userRouter.POST("admin_register")
	}
}
