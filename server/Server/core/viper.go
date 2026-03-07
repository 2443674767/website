package core

import (
	"FCSoftRealTimeMES/Server/core/internal"
	"FCSoftRealTimeMES/Server/global"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

func Viper() *viper.Viper {
	config := getConfigPath()

	v := viper.New()

	v.SetConfigFile(config)
	v.SetConfigType("yaml")
	err := v.ReadInConfig()
	if err != nil {
		panic(fmt.Errorf("Fatal error config file: %s \n", err))
	}
	v.WatchConfig()

	v.OnConfigChange(func(e fsnotify.Event) {
		fmt.Println("Config file changed:", e.Name)
		if err = v.Unmarshal(&global.CONFIG); err != nil {
			fmt.Println(err)
		}
	})
	if err = v.Unmarshal(&global.CONFIG); err != nil {
		panic(fmt.Errorf("Fatal error config file: %s \n", err))
	}

	global.CONFIG.AutoCode.Root, _ = filepath.Abs("..") //filepath.Abs :获取相对路径 ".." 的绝对路径
	return v
}

func getConfigPath() (config string) {

	flag.StringVar(&config, "c", "", "choose config file.")

	flag.Parse()

	if config != "" {
		fmt.Printf("使用命令行的 ‘-c’ 参数传递值, config 路径是 %s\n", config)
		return
	}

	if env := os.Getenv(internal.ConfigEnv); env != "" {
		config = env
		fmt.Printf("使用 %s 环境变量, config 的路径是 %s\n", internal.ConfigEnv, config)
		return
	}

	switch gin.Mode() {
	case gin.DebugMode:
		config = internal.ConfigDebugFile
	case gin.ReleaseMode:
		config = internal.ConfigReleaseFile
	case gin.TestMode:
		config = internal.ConfigTestFile
	}
	fmt.Printf("正在使用 gin 的 %s 模式运行, config 路径是 %s\n", gin.Mode(), config)

	_, err := os.Stat(config)

	if err != nil || os.IsNotExist(err) {
		config = internal.ConfigDefault
		fmt.Printf("配置文件路径不存在，使用默认配置文件路径 %s\n", config)
	}

	return
}
