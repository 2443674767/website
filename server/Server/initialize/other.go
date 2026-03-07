package initialize

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/utils"
	"bufio"
	"os"
	"strings"

	"github.com/songzhibin97/gkit/cache/local_cache"
)

func OtherInit() {
	dr, err := utils.ParseDuration(global.CONFIG.JWT.ExpiresTime)
	if err != nil {
		panic(err)
	}
	_, err = utils.ParseDuration(global.CONFIG.JWT.BufferTime)
	if err != nil {
		panic(err)
	}
	global.BlackCache = local_cache.NewCache(
		local_cache.SetDefaultExpire(dr))
	//导入配置
	file, err := os.Open("go.mod")

	if err == nil && global.CONFIG.AutoCode.Module == "" {
		scanner := bufio.NewScanner(file)
		scanner.Scan()
		//获取当前模块名
		global.CONFIG.AutoCode.Module = strings.TrimPrefix(scanner.Text(), "module ")
	}
}
