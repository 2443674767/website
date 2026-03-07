package config

type Server struct {
	System        System          `mapstructure:"system" json:"system" yaml:"system"`
	AutoCode      Autocode        `mapstructure:"autocode" json:"autocode" yaml:"autocode"`
	JWT           JWT             `mapstructure:"jwt" json:"jwt" yaml:"jwt"`
	Zap           Zap             `mapstructure:"zap" json:"zap" yaml:"zap"`
	Mysql         Mysql           `mapstructure:"mysql" json:"mysql" yaml:"mysql"`
	Pgsql         Pgsql           `mapstructure:"pgsql" json:"pgsql" yaml:"pgsql"`
	DBList        []SpecializedDB `mapstructure:"db-list" json:"db-list" yaml:"db-list"`
	Redis         Redis           `mapstructure:"redis" json:"redis" yaml:"redis"`
	RedisList     []Redis         `mapstructure:"redis-list" json:"redis-list" yaml:"redis-list"`
	Mongo         Mongo           `mapstructure:"mongo" json:"mongo" yaml:"mongo"`
	MCP           MCP             `mapstructure:"mcp" json:"mcp" yaml:"mcp"`
	Captcha       Captcha         `mapstructure:"captcha" json:"captcha" yaml:"captcha"`
	Local         Local           `mapstructure:"local" json:"local" yaml:"local"`
	Websocket     WebSocket       `mapstructure:"websocket" json:"websocket" yaml:"websocket"`
	WebsocketList []WebSocket     `mapstructure:"websocket-list" json:"websocket-list" yaml:"websocket-list"`
}
