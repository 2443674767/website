package system

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/model/common/response"
	systemRes "FCSoftRealTimeMES/Server/model/system/response"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mojocn/base64Captcha"
	"go.uber.org/zap"
)

// 当开启多服务器部署时，替换下面的配置，使用redis共享存储验证码
// var store = captcha.NewDefaultRedisStore()
var store = base64Captcha.DefaultMemStore

type BaseApi struct{}

func (b *BaseApi) Captcha(c *gin.Context) {
	// 验证码是否开启
	openCaptcha := global.CONFIG.Captcha.OpenCaptcha
	openCaptchaTimeOut := global.CONFIG.Captcha.OpenCaptchaTimeOut
	key := c.ClientIP()
	// ip 对应 验证码
	v, ok := global.BlackCache.Get(key)
	if !ok {
		// redis 过期时间
		global.BlackCache.Set(key, 1, time.Second*time.Duration(openCaptchaTimeOut))
	}

	var breq bool = openCaptcha == 0 || openCaptcha < interfaceToInt(v)

	// 字符，公式，验证码配置
	// 默认数字 driver
	driver := base64Captcha.NewDriverDigit(global.CONFIG.Captcha.ImgHeight, global.CONFIG.Captcha.ImgWidth, global.CONFIG.Captcha.KeyLong, 0.7, 80)
	cp := base64Captcha.NewCaptcha(driver, store)
	id, b64s, _, err := cp.Generate()
	if err != nil {
		global.LOG.Error("验证码获取失败!", zap.Error(err))
		response.FailWithMessage("验证码获取失败", c)
		return
	}
	// 返回的验证码放到<Img>下可以显示
	response.OkWithDetailed(systemRes.SysCaptchaResponse{
		CaptchaId:     id,
		PicPath:       b64s,
		CaptchaLength: global.CONFIG.Captcha.KeyLong,
		OpenCaptcha:   breq,
	}, "验证码获取成功", c)
}

func interfaceToInt(v interface{}) (i int) {
	switch v := v.(type) {
	case int:
		i = v
	default:
		i = 0
	}
	return
}
