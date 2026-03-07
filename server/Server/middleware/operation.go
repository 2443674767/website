package middleware

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/model/system"
	"FCSoftRealTimeMES/Server/utils"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 对象池，用于缓存和复用临时对象
var respPool sync.Pool
var bufferSize = 1024

// 对连接缓冲区进行初始化
func init() {
	respPool.New = func() interface{} {
		return make([]byte, bufferSize)
	}
}

// OperationRecord 记录http请求日志 的中间件
func OperationRecord() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 声明变量用于存储请求体内容和用户ID
		var body []byte
		var userId int
		// 处理非GET请求的请求体
		if c.Request.Method != http.MethodGet {
			var err error
			// 将请求全部读取
			body, err = io.ReadAll(c.Request.Body)
			if err != nil {
				global.LOG.Error("read body from request error", zap.Error(err))
			} else {
				//将一个只读的字节数据转换为一个实现了 io.ReadCloser 接口的对象
				c.Request.Body = io.NopCloser(bytes.NewBuffer(body))
			}
		} else {
			//请求 URL 中的查询参数部分
			query := c.Request.URL.RawQuery
			//将 URL 编码的字符串解码回原始形式   任意%后必须跟两个16进制
			query, _ = url.QueryUnescape(query)
			// 多个url 路径参数
			split := strings.Split(query, "&")
			m := make(map[string]string)
			for _, v := range split {
				kv := strings.Split(v, "=")
				if len(kv) == 2 {
					m[kv[0]] = kv[1]
				}
			}
			// 序列化为JSON格式的字节数组
			body, _ = json.Marshal(&m)
		}
		claims, _ := utils.GetClaims(c)
		if claims != nil && claims.BaseClaims.ID != 0 {
			userId = int(claims.BaseClaims.ID)
		} else {
			id, err := strconv.Atoi(c.Request.Header.Get("x-user-id"))
			if err != nil {
				userId = 0
			}
			userId = id
		}
		record := system.SysOperationRecord{
			Ip:     c.ClientIP(),
			Method: c.Request.Method,
			Path:   c.Request.URL.Path,
			Agent:  c.Request.UserAgent(),
			Body:   "",
			UserID: userId,
		}
		// 上传文件 日志进行截断操作
		if strings.Contains(c.GetHeader("Content-Type"), "multipart/form-data") {
			record.Body = "[文件]"
		} else {
			if len(body) > bufferSize {
				record.Body = "[超出记录长度]"
			} else {
				record.Body = string(body)
			}
		}

		//拦截和记录HTTP响应体
		writer := responseBodyWriter{
			ResponseWriter: c.Writer,
			body:           &bytes.Buffer{},
		}
		c.Writer = writer
		now := time.Now()

		c.Next()

		//从 now 这个时间点开始，到当前执行这行代码的时刻所经过的时间间隔
		latency := time.Since(now)
		//筛选出所有私有错误  转换为一个字符串表示形式
		record.ErrorMessage = c.Errors.ByType(gin.ErrorTypePrivate).String()

		record.Status = c.Writer.Status()
		record.Latency = latency
		record.Resp = writer.body.String()

		if strings.Contains(c.Writer.Header().Get("Pragma"), "public") ||
			strings.Contains(c.Writer.Header().Get("Expires"), "0") ||
			strings.Contains(c.Writer.Header().Get("Cache-Control"), "must-revalidate, post-check=0, pre-check=0") ||
			strings.Contains(c.Writer.Header().Get("Content-Type"), "application/force-download") ||
			strings.Contains(c.Writer.Header().Get("Content-Type"), "application/octet-stream") ||
			strings.Contains(c.Writer.Header().Get("Content-Type"), "application/vnd.ms-excel") ||
			strings.Contains(c.Writer.Header().Get("Content-Type"), "application/download") ||
			strings.Contains(c.Writer.Header().Get("Content-Disposition"), "attachment") ||
			strings.Contains(c.Writer.Header().Get("Content-Transfer-Encoding"), "binary") {
			if len(record.Resp) > bufferSize {
				// 截断
				record.Body = "超出记录长度"
			}
		}
		if err := global.DB.Create(&record).Error; err != nil {
			global.LOG.Error("create operation record error", zap.Error(err))
		}
	}
}

type responseBodyWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

// 装饰器模式
func (r responseBodyWriter) Write(b []byte) (int, error) {
	//将数据 b 写入到自定义的缓冲区 r.body 中
	r.body.Write(b)
	//将同样的数据 b 写入到原始的 http.ResponseWriter 中（用于实际发送给客户端）
	return r.ResponseWriter.Write(b)
}
