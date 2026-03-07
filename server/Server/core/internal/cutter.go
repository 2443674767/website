package internal

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Cutter 实现 io.Writer 接口
// 用于日志切割, strings.Join([]string{director,layout, formats..., level+".log"}, os.PathSeparator)
type Cutter struct {
	level        string        // 日志级别(debug, info, warn, error, dpanic, panic, fatal)
	layout       string        // 时间格式 2006-01-02 15:04:05
	formats      []string      // 自定义参数([]string{Director,"2006-01-02", "business"(此参数可不写), level+".log"}
	director     string        // 日志文件夹
	retentionDay int           //日志保留天数
	file         *os.File      // 文件句柄
	mutex        *sync.RWMutex // 读写锁
}

type CutterOption func(*Cutter)

// CutterWithLayout 时间格式
func CutterWithLayout(layout string) CutterOption {
	return func(cutter *Cutter) {
		cutter.layout = layout
	}
}

// CutterWithFormats 格式化参数
func CutterWithFormats(format ...string) CutterOption {
	return func(cutter *Cutter) {
		if len(format) > 0 {
			cutter.formats = format
		}
	}
}

func NewCutter(director string, level string, retentionDay int, options ...CutterOption) *Cutter {
	rotate := &Cutter{
		level:        level,
		director:     director,
		retentionDay: retentionDay,
		mutex:        new(sync.RWMutex),
	}
	//对每一个函数切片传入 rotate 参数
	for i := 0; i < len(options); i++ {
		options[i](rotate)
	}
	return rotate
}

func (c *Cutter) Sync() error {
	c.mutex.Lock()
	//// 确保锁会被释放
	defer c.mutex.Unlock()

	if c.file != nil {
		return c.file.Sync()
	}
	return nil
}

// 自动记录  必要时自动删除
func (c *Cutter) Write(bytes []byte) (n int, err error) {
	c.mutex.Lock()
	defer func() {
		if c.file != nil {
			_ = c.file.Close()
			c.file = nil
		}
		c.mutex.Unlock()
	}()

	length := len(c.formats)
	values := make([]string, 0, 3+length)
	//日志文件夹
	values = append(values, c.director)
	if c.layout != "" {
		//时间格式
		values = append(values, time.Now().Format(c.layout))
	}
	//自定义参数
	for i := 0; i < length; i++ {
		values = append(values, c.formats[i])
	}
	values = append(values, c.level+".log")

	//文件路径
	filename := filepath.Join(values...)
	//获取路径中的目录部分
	director := filepath.Dir(filename)

	err = os.MkdirAll(director, os.ModePerm)
	if err != nil {
		return 0, err
	}
	//日志文件夹 和  保留天数
	err = removeNDaysFolders(c.director, c.retentionDay)
	if err != nil {
		return 0, err
	}
	c.file, err = os.OpenFile(filename, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return 0, err
	}
	return c.file.Write(bytes)
}

// 增加日志目录文件清理 小于等于零的值默认忽略不再处理
func removeNDaysFolders(dir string, days int) error {
	//保留天数小于0
	if days <= 0 {
		return nil
	}
	// 计算截止时间：当前时间往前推指定的天数
	cutoff := time.Now().AddDate(0, 0, -days)
	//// 遍历指定目录及其所有子目录
	return filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		// 如果是目录，且修改时间早于截止时间，且不是根目录本身
		if info.IsDir() && info.ModTime().Before(cutoff) && path != dir {
			// 递归删除该目录及其所有内容
			err = os.RemoveAll(path)
			if err != nil {
				return err
			}
		}
		return nil
	})
}
