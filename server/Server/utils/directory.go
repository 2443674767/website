package utils

import (
	"errors"
	"os"
)

func PathExists(path string) (bool, error) {
	fileInfo, err := os.Stat(path)
	if err == nil {
		//目录
		if fileInfo.IsDir() {
			return true, nil
		}
		//文件
		return false, errors.New("存在同名文件")
	}
	//判断报错信息
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}
