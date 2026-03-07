package utils

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/model/system"
	systemReq "FCSoftRealTimeMES/Server/model/system/request"
	"net"
	"time"

	"github.com/gin-gonic/gin"
)

// ClearToken 清除token
func ClearToken(c *gin.Context) {
	host, _, err := net.SplitHostPort(c.Request.Host)
	if err != nil {
		host = c.Request.Host
	}
	if net.ParseIP(host) != nil {
		// Cookie 名称 Cookie 值  最长时间	路径   域名    是否仅 HTTPS	是否仅 HTTP
		c.SetCookie("x-token", "", -1, "/", "", false, false)
	} else {
		c.SetCookie("x-token", "", -1, "/", host, false, false)
	}
}

// SetToken 给来源的Web添加
func SetToken(c *gin.Context, token string, maxAge int) {
	// 切割获取来源的域名
	host, _, err := net.SplitHostPort(c.Request.Host)
	if err != nil {
		host = c.Request.Host
	}
	if net.ParseIP(host) != nil {
		// Cookie 名称 Cookie 值  最长时间	路径   域名    是否仅 HTTPS	是否仅 HTTP
		c.SetCookie("x-token", token, maxAge, "/", "", false, false)
	} else {
		c.SetCookie("x-token", token, maxAge, "/", host, false, false)
	}
}

func GetToken(c *gin.Context) string {
	token := c.Request.Header.Get("x-token")
	if token == "" {
		// 获取JWT 令牌
		j := NewJWT()
		// 返回Cookie
		token, _ = c.Cookie("x-token")
		claims, err := j.ParseToken(token)
		if err != nil {
			global.LOG.Error("write cookie token error, 请检查请求头是否存在x-token且claims是否为规定结构")
			return token
		}
		// 过期时间的剩余分钟数   JWT 的过期时间戳 - 当前时间戳
		SetToken(c, token, int((claims.ExpiresAt.Unix()-time.Now().Unix())/60))
	}
	return token
}

func GetClaims(c *gin.Context) (*systemReq.CustomClaims, error) {
	token := GetToken(c)
	j := NewJWT()
	claims, err := j.ParseToken(token)
	if err != nil {
		global.LOG.Error("获取 jwt 解析信息失败，检查请求头是否存在 x-token")
	}
	return claims, err
}

func LoginToken(user system.Login) (token string, claims systemReq.CustomClaims, err error) {
	j := NewJWT()
	claims = j.CreateClaims(systemReq.BaseClaims{
		UUID:        user.GetUUID(),
		ID:          user.GetUserId(),
		NickName:    user.GetNickname(),
		Username:    user.GetUsername(),
		AuthorityId: user.GetAuthorityId(),
	})
	token, err = j.CreateToken(claims)
	return
}
