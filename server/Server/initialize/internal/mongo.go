package internal

import (
	"context"
	"fmt"

	"github.com/qiniu/qmgo/options"
	"go.mongodb.org/mongo-driver/event"
	opt "go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"
)

// Mongo 创建全局实例
var Mongo = new(mongo)

type mongo struct{}

func (m *mongo) GetClientOptions() []options.ClientOptions {
	// MongoDB 命令监控器，用于跟踪和记录所有数据库操作的详细日志
	cmdMonitor := &event.CommandMonitor{
		// 命令开始执行时
		Started: func(ctx context.Context, event *event.CommandStartedEvent) {
			// 请求唯一标识符   数据库名称   执行的命令（BSON格式）
			zap.L().Info(fmt.Sprintf("[MongoDB:%d][database:%s] %s\n", event.RequestID, event.DatabaseName, event.Command))
		},
		// 命令成功完成时
		Succeeded: func(ctx context.Context, event *event.CommandSucceededEvent) {
			// 请求唯一标识符			执行耗时		命令返回结果
			zap.L().Info(fmt.Sprintf("[MongoDB][RequestID:%d] [%s] %s\n", event.RequestID, event.Duration.String(), event.Reply), zap.String("business", "mongo"))
		},
		// 命令执行失败时			执行耗时			错误信息
		Failed: func(ctx context.Context, event *event.CommandFailedEvent) {
			zap.L().Error(fmt.Sprintf("[MongoDB][RequestID:%d] [%s] %s\n", event.RequestID, event.Duration.String(), event.Failure), zap.String("business", "mongo"))
		},
	}
	return []options.ClientOptions{{ClientOptions: &opt.ClientOptions{Monitor: cmdMonitor}}}
}
