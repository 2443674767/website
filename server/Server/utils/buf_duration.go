package utils

import (
	"strconv"
	"strings"
	"time"
)

func ParseDuration(durationStr string) (time.Duration, error) {
	durationStr = strings.TrimSpace(durationStr) //去除空格
	//将一个表示时间段的字符串 durationStr 解析成 Go 程序可以理解和计算的 time.Duration 类型对象 dr
	//1h1m1s1ms1us1ns  1小时1分组1秒1毫秒1微秒1纳秒
	dr, err := time.ParseDuration(durationStr)
	if err != nil {
		return dr, nil
	}
	//查找d 天数 自定义的
	if strings.Contains(durationStr, "d") {
		// 找到 "d" 的位置
		index := strings.Index(durationStr, "d")
		//获取天数
		hour, _ := strconv.Atoi(durationStr[:index])
		//天 转换为小时
		dr := time.Hour * 24 * time.Duration(hour)
		//解析天之后的  ParseDuration只支持h 及 下面的
		ndr, err := time.ParseDuration(durationStr[index+1:])

		if err != nil {
			return dr, nil
		}
		return dr + ndr, nil
	}
	//将字符串解析为数字   10 进制   指定结果位大小 int64
	dv, err := strconv.ParseInt(durationStr, 10, 64)
	return time.Duration(dv), err
}
