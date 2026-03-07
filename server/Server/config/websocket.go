package config

type WebSocket struct {
	Name            string `mapstructure:"name" json:"name" yaml:"name"` // 代表当前实例的名字
	Addr            int    `mapstructure:"addr" json:"addr" yaml:"addr"` // ip:端口 值
	ReadBufferSize  int    `mapstructure:"read_buffer_size" json:"read_buffer_size" yaml:"read_buffer_size"`
	WriteBufferSize int    `mapstructure:"write_buffer_size" json:"write_buffer_size" yaml:"write_buffer_size"`
	UseCluster      bool   `mapstructure:"useCluster" json:"useCluster" yaml:"useCluster"` // 是否使用多个同时连接
}
