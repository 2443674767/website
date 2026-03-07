package response

type SysCaptchaResponse struct {
	CaptchaId     string `json:"captchaId"`     //验证码id
	PicPath       string `json:"picPath"`       //图片路径
	CaptchaLength int    `json:"captchaLength"` //验证码长度
	OpenCaptcha   bool   `json:"openCaptcha"`   //是否验证
}
