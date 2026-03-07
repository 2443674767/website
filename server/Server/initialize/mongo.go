package initialize

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/initialize/internal"
	"FCSoftRealTimeMES/Server/utils"
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pkg/errors"
	"github.com/qiniu/qmgo"
	"github.com/qiniu/qmgo/options"
	"go.mongodb.org/mongo-driver/bson"
	option "go.mongodb.org/mongo-driver/mongo/options"
)

var Mongo = new(mongo)

type (
	mongo struct{}
	Index struct {
		V    any      `bson:"v"`
		Ns   any      `bson:"ns"`
		Key  []bson.E `bson:"key"`
		Name string   `bson:"name"`
	}
)

func (m *mongo) Initialization() error {
	// 存储多个客户端配置选项
	var opts []options.ClientOptions
	// 是否使用zap 日志管理
	if global.CONFIG.Mongo.IsZap {
		opts = internal.Mongo.GetClientOptions()
	}
	//空的、非 nil 的根 Context
	ctx := context.Background()
	config := &qmgo.Config{
		Uri:              global.CONFIG.Mongo.Uri(),
		Coll:             global.CONFIG.Mongo.Coll,
		Database:         global.CONFIG.Mongo.Database,
		MinPoolSize:      &global.CONFIG.Mongo.MinPoolSize,
		MaxPoolSize:      &global.CONFIG.Mongo.MaxPoolSize,
		SocketTimeoutMS:  &global.CONFIG.Mongo.SocketTimeoutMs,
		ConnectTimeoutMS: &global.CONFIG.Mongo.ConnectTimeoutMs,
	}
	if global.CONFIG.Mongo.Username != "" && global.CONFIG.Mongo.Password != "" {
		config.Auth = &qmgo.Credential{
			Username:   global.CONFIG.Mongo.Username,
			Password:   global.CONFIG.Mongo.Password,
			AuthSource: global.CONFIG.Mongo.AuthSource,
		}
	}
	client, err := qmgo.Open(ctx, config, opts...)

	if err != nil {
		return errors.Wrap(err, "连接 mongodb 数据库失败！")
	}
	global.MONGO = client
	err = m.Indexes(ctx)
	if err != nil {
		return err
	}
	return nil
}

func (m *mongo) Indexes(ctx context.Context) error {
	// 创建一个空的索引映射
	indexMap := map[string][][]string{}
	for collection, indexes := range indexMap {
		// 创建MongoDB索引
		err := m.CreateIndexes(ctx, collection, indexes)
		if err != nil {
			return err
		}
	}
	return nil
}

// CreateIndexes 创建MongoDB索引的方法
func (m *mongo) CreateIndexes(ctx context.Context, name string, indexes [][]string) error {
	// 获取集合
	collection, err := global.MONGO.Database.Collection(name).CloneCollection()
	if err != nil {
		return errors.Wrapf(err, "获取[%s]的表对象失败!", name)
	}
	// 获取现有索引
	list, err := collection.Indexes().List(ctx)
	if err != nil {
		return errors.Wrapf(err, "获取[%s]的索引对象失败!", name)
	}
	// 定义存储索引实体的切片
	var entities []Index
	// 将索引列表数据解析到 entities 切片中
	err = list.All(ctx, &entities)
	if err != nil {
		return errors.Wrapf(err, "获取[%s]的索引列表失败!", name)
	}
	length := len(indexes)
	// 创建map用于存储处理后的索引信息，key为索引键的字符串表示，value 为原始索引字段数组
	indexMap1 := make(map[string][]string, length)
	// 遍历所有创建的索引
	for i := 0; i < length; i++ {
		sort.Strings(indexes[i]) // 对索引key进行排序, 在使用bson.M搜索时, bson会自动按照key的字母顺序进行排序
		length1 := len(indexes[i])
		keys := make([]string, 0, length1)
		// 遍历当前索引的所有字段
		for j := 0; j < length1; j++ {
			// 检查字段名是否以"-"开头（表示降序索引）
			if indexes[i][j][0] == '-' {
				// 如果是降序索引，添加字段名和"-1"
				keys = append(keys, indexes[i][j], "-1")
				continue
			}
			// 如果是升序索引，添加字段名和"1"
			keys = append(keys, indexes[i][j], "1")
		}
		// 将索引键部分用"_"连接成字符串作为map的key
		key := strings.Join(keys, "_")
		// 检查这个索引键是否已经存在（防止重复索引）
		_, o1 := indexMap1[key]
		if o1 {
			return errors.Errorf("索引[%s]重复!", key)
		}
		// 将索引信息存储到map中
		indexMap1[key] = indexes[i]
	}
	length = len(entities)
	// 创建map用于存储现有索引的信息，key为索引名，value为字段映射
	indexMap2 := make(map[string]map[string]string, length)
	for i := 0; i < length; i++ {
		// 检查当前索引名是否已存在于map中
		v1, o1 := indexMap2[entities[i].Name]
		if !o1 {
			// 如果不存在，获取索引键的数量
			keyLength := len(entities[i].Key)
			v1 = make(map[string]string, keyLength)
			// 遍历索引的所有键
			for j := 0; j < keyLength; j++ {
				v2, o2 := v1[entities[i].Key[j].Key]
				if !o2 {
					// 如果字段不存在，重新创建map
					v1 = make(map[string]string)
				}
				v2 = entities[i].Key[j].Key
				v1[entities[i].Key[j].Key] = v2
				// 将字段映射存储到索引map中
				indexMap2[entities[i].Name] = v1
			}
		}
	}
	// 遍历所有要创建的索引
	for k1, v1 := range indexMap1 {
		_, o2 := indexMap2[k1]
		if o2 {
			// 如果索引已存在，跳过创建
			continue
		} // 索引存在
		// 检查索引名长度是否超过127字节（MongoDB限制）
		if len(fmt.Sprintf("%s.%s.$%s", collection.Name(), name, v1)) > 127 {
			// 如果超长，使用MD5哈希作为索引名
			err = global.MONGO.Database.Collection(name).CreateOneIndex(ctx, options.IndexModel{
				Key: v1,
				// 设置索引选项，使用MD5作为索引名
				IndexOptions: option.Index().SetName(utils.MD5V([]byte(k1))),
				// IndexOptions: option.Index().SetName(utils.MD5V([]byte(k1))).SetExpireAfterSeconds(86400), // SetExpireAfterSeconds(86400) 设置索引过期时间, 86400 = 1天
			})
			if err != nil {
				return errors.Wrapf(err, "创建索引[%s]失败!", k1)
			}
			return nil
		}
		err = global.MONGO.Database.Collection(name).CreateOneIndex(ctx, options.IndexModel{
			Key: v1,
			// 设置索引选项，设置过期时间
			IndexOptions: option.Index().SetExpireAfterSeconds(86400),
			// IndexOptions: option.Index().SetName(utils.MD5V([]byte(k1))).SetExpireAfterSeconds(86400), // SetExpireAfterSeconds(86400) 设置索引过期时间(秒), 86400 = 1天
		})
		if err != nil {
			return errors.Wrapf(err, "创建索引[%s]失败!", k1)
		}
	}
	return nil
}
