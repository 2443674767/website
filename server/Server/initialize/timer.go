package initialize

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/task"
	"fmt"

	"github.com/robfig/cron/v3"
)

func Timer() {
	go func() {
		// 声明一个 cron.Option 类型的切片，用于存储配置选项
		var option []cron.Option
		// WithSeconds 使用包含秒字段的时间格式、将秒级精度选项添加到选项列表中
		option = append(option, cron.WithSeconds())
		// 清理DB定时任务
		_, err := global.Timer.AddTaskByFunc("ClearDB", "@daily", func() {
			// 定时任务方法定在task文件包中
			err := task.ClearTable(global.DB)
			if err != nil {
				fmt.Println("timer error:", err)
			}
		}, "定时清理数据库[日志，黑名单]内容", option...)
		if err != nil {
			fmt.Println("add timer error:", err)
		}

		// 其他定时任务定在这里 参考上方使用方法

		//_, err := global.Timer.AddTaskByFunc("定时任务标识", "corn表达式", func() {
		//	具体执行内容...
		//  ......
		//}, option...)
		//if err != nil {
		//	fmt.Println("add timer error:", err)
		//}
	}()
}
