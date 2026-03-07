package system

import "FCSoftRealTimeMES/Server/service"

type ApiGroup struct {
	SystemApiApi
	BaseApi
}

var (
	apiService  = service.ServiceGroupApp.SystemServiceGroup.ApiService
	userService = service.ServiceGroupApp.SystemServiceGroup.UserService
	jwtService  = service.ServiceGroupApp.SystemServiceGroup.JwtService
)
