package system

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/model/common/response"
	"FCSoftRealTimeMES/Server/model/system"
	systemReq "FCSoftRealTimeMES/Server/model/system/request"
	systemRes "FCSoftRealTimeMES/Server/model/system/response"
	"FCSoftRealTimeMES/Server/utils"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Login
// @Tags     Base
// @Summary  用户登录
// @Produce   application/json
// @Param    data  body      systemReq.Login                                             true  "用户名, 密码, 验证码"
// @Success  200   {object}  response.Response{data=systemRes.LoginResponse,msg=string}  "返回包括用户信息,token,过期时间"
// @Router   /base/login [post]
func (b *BaseApi) Login(c *gin.Context) {
	// 登录请求结构体
	var login systemReq.Login
	// 转换
	err := c.ShouldBindJSON(&login)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	// 这里可以对接收到的请求头进行校验，防止为空或者不满足格式
	//err = utils

	//获取客户端的真实 IP 地址
	key := c.ClientIP()
	// 判断验证码是否开启
	openCaptcha := global.CONFIG.Captcha.OpenCaptcha               // 是否开启防爆次数
	openCaptchaTimeOut := global.CONFIG.Captcha.OpenCaptchaTimeOut // 缓存超时时间
	// 查找ip是否在黑名单
	v, ok := global.BlackCache.Get(key)
	if !ok {
		global.BlackCache.Set(key, 1, time.Second*time.Duration(openCaptchaTimeOut))
	}

	//验证码先注释
	var breq bool = openCaptcha == 0 || openCaptcha < interfaceToInt(v)

	// 校验验证码id 和验证码
	if breq && !store.Verify(login.CaptchaId, login.Captcha, true) {
		// 当前ip 的 验证码 次数+1
		global.BlackCache.Increment(key, 1)
		response.FailWithMessage("验证码错误", c)
		return
	}

	u := &system.SysUser{Username: login.Username, Password: login.Password}
	user, err := userService.Login(u)
	if err != nil {
		global.LOG.Error("登陆失败!用户名不存在或者密码错误", zap.Error(err))
		//验证码次数+1
		global.BlackCache.Increment(key, 1)
		response.FailWithMessage("用户名不存在或者密码错误", c)
		return
	}
	if user.Enable != 1 {
		global.LOG.Error("登陆失败！用户被禁止登陆")
		global.BlackCache.Increment(key, 1)
		response.FailWithMessage("登陆失败！用户被禁止登陆", c)
		return
	}
	b.TokenText(c, *user)
}

// TokenText 登陆校验成功后 jwt 发给前端
func (b *BaseApi) TokenText(c *gin.Context, user system.SysUser) {
	token, claims, err := utils.LoginToken(&user)

	if err != nil {
		global.LOG.Error("获取token失败！", zap.Error(err))
		response.FailWithMessage("获取token失败", c)
		return
	}

	// 单点登录拦截
	if !global.CONFIG.System.UseMultipoint {
		utils.SetToken(c, token, int(claims.RegisteredClaims.ExpiresAt.Unix()-time.Now().Unix()))
		response.OkWithDetailed(systemRes.LoginResponse{
			User:      user,
			Token:     token,
			ExpiresAt: claims.RegisteredClaims.ExpiresAt.Unix() * 1000,
		}, "登录成功", c)
		return
	}

	//// 以下暂时忽略   多点登录拦截
	//if jwtStr, err := jwtService.GetRedisJWT(user.Username); err == redis.Nil {
	//	if err := utils.SetRedisJWT(token, user.Username); err != nil {
	//		global.ZY_LOG.Error("设置登录状态失败!", zap.Error(err))
	//		response.FailWithMessage("设置登录状态失败", c)
	//		return
	//	}
	//	utils.SetToken(c, token, int(claims.RegisteredClaims.ExpiresAt.Unix()-time.Now().Unix()))
	//	response.OkWithDetailed(systemRes.LoginResponse{
	//		User:      user,
	//		Token:     token,
	//		ExpiresAt: claims.RegisteredClaims.ExpiresAt.Unix() * 1000,
	//	}, "登录成功", c)
	//} else if err != nil {
	//	global.ZY_LOG.Error("设置登录状态失败!", zap.Error(err))
	//	response.FailWithMessage("设置登录状态失败", c)
	//} else {
	//	var blackJWT system.JwtBlacklist
	//	blackJWT.Jwt = jwtStr
	//	if err := jwtService.JsonInBlacklist(blackJWT); err != nil {
	//		response.FailWithMessage("jwt作废失败", c)
	//		return
	//	}
	//	if err := utils.SetRedisJWT(token, user.GetUsername()); err != nil {
	//		response.FailWithMessage("设置登录状态失败", c)
	//		return
	//	}
	//	utils.SetToken(c, token, int(claims.RegisteredClaims.ExpiresAt.Unix()-time.Now().Unix()))
	//	response.OkWithDetailed(systemRes.LoginResponse{
	//		User:      user,
	//		Token:     token,
	//		ExpiresAt: claims.RegisteredClaims.ExpiresAt.Unix() * 1000,
	//	}, "登录成功", c)
	//}

}
