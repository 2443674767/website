package internal

import (
	"FCSoftRealTimeMES/Server/global"
	"os"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type ZapCore struct {
	level        zapcore.Level //日志等级
	zapcore.Core               //Core 包含三个要素 决定哪些级别的日志会被记录、如何编码日志条目（JSON、Console 等格式）、日志写入到哪里（文件、标准输出、网络等）
}

func NewZapCore(level zapcore.Level) *ZapCore {
	//获取日志等级和记录条目
	entity := &ZapCore{level: level}
	syncer := entity.WriteSyncer()

	//可以将不同类型 输出不同位置
	levelEnabler := zap.LevelEnablerFunc(func(l zapcore.Level) bool {
		return l == level
	})
	entity.Core = zapcore.NewCore(global.CONFIG.Zap.Encoder(), syncer, levelEnabler)
	return entity
}

func (z *ZapCore) WriteSyncer(formats ...string) zapcore.WriteSyncer {
	//返回日志管理
	cutter := NewCutter(
		global.CONFIG.Zap.Director,
		z.level.String(),
		global.CONFIG.Zap.RetentionDay,
		CutterWithLayout(time.DateOnly),
		CutterWithFormats(formats...),
	)
	//是否输出控制台
	if global.CONFIG.Zap.LogInConsole {
		//将日志输出多个目标、   cutter  一个自定义的日志切割器
		//写入磁盘时 同步
		multiSyncer := zapcore.NewMultiWriteSyncer(os.Stdout, cutter)
		//io.Writer 接口的对象包装成 zapcore.WriteSyncer 接口
		return zapcore.AddSync(multiSyncer)
	}
	return zapcore.AddSync(cutter)
}

func (z *ZapCore) Enabled(level zapcore.Level) bool {
	return z.level == level
}

func (z *ZapCore) With(fields []zapcore.Field) zapcore.Core {
	return z.Core.With(fields)
}

func (z *ZapCore) Check(entry zapcore.Entry, check *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if z.Enabled(entry.Level) {
		return check.AddCore(entry, z)
	}
	return check
}

// 实现动态路径切换功能
func (z *ZapCore) Write(entry zapcore.Entry, fields []zapcore.Field) error {
	//遍历所有日志字段
	for i := 0; i < len(fields); i++ {
		//检查特定的业务字段
		if fields[i].Key == "business" || fields[i].Key == "folder" || fields[i].Key == "directory" {
			//根据字段值创建新的写入同步器
			syncer := z.WriteSyncer(fields[i].String)
			//重新创建 Core 核心组件
			z.Core = zapcore.NewCore(global.CONFIG.Zap.Encoder(), syncer, z.level)
		}
	}
	return z.Core.Write(entry, fields)
}

func (z *ZapCore) Sync() error {
	return z.Core.Sync()
}
