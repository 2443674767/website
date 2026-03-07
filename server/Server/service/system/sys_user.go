package system

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/model/system"
	"FCSoftRealTimeMES/Server/utils"
	"errors"
	"fmt"
)

type UserService struct{}

var UserServiceApp = new(UserService)

func (baseService *UserService) Login(u *system.SysUser) (userInter *system.SysUser, err error) {
	if global.DB == nil {
		return nil, fmt.Errorf("数据库不存在")
	}
	var user system.SysUser
	//Preload 预加载关联数据
	err = global.DB.Where("username = ?", u.Username).Preload("Authorities").Preload("Authority").First(&user).Error

	if err == nil {
		// 比较密码
		if ok := utils.BcryptCheck(u.Password, user.Password); !ok {
			return nil, errors.New("密码错误")
		}
		// 这个需要重新设计一下
		MenuServiceApp.UserAuthorityDefaultRouter(&user)
	}
	return &user, err
}
