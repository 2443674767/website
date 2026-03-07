package common

type ClearDB struct {
	TableName    string // 表名
	CompareField string // 创建时间
	Interval     string // 存储时长
}
