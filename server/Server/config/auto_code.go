package config

type Autocode struct {
	Root   string `mapstructure:"root" json:"root" yaml:"root"`       //root路径 项目路径
	Module string `mapstructure:"module" json:"module" yaml:"module"` //当前项目模块名
}
