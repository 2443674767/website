package utils

import (
	"crypto/md5"
	"encoding/hex"

	"golang.org/x/crypto/bcrypt"
)

// BcryptCheck 对比明文密码和数据库的哈希值
func BcryptCheck(password, hash string) bool {
	//验证密码是否与哈希值匹配
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

func MD5V(str []byte, b ...byte) string {
	// 创建一个新的MD5哈希计算器实例
	h := md5.New()
	// 将主要数据 str 写入哈希计算器
	h.Write(str)
	// 计算最终的MD5哈希值并返回16进制字符串
	return hex.EncodeToString(h.Sum(b))
}
