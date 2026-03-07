package system

import "FCSoftRealTimeMES/Server/global"

type JwtBlacklist struct {
	global.ModelDB
	Jwt string `gorm:"type:text;comment:jwt"` // 令牌加密字符串
}
