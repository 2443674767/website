package system

import api "FCSoftRealTimeMES/Server/api"

type RouterGroup struct {
	ApiRouter
	UserRouter
	BaseRouter
}

var (
	// dbApi = api.ApiGroupApp.SystemApiGroup.DBApi
	apiRouterApi = api.ApiGroupApp.SystemApiGroup.SystemApiApi
	baseApi      = api.ApiGroupApp.SystemApiGroup.BaseApi
)
