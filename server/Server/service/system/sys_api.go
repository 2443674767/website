package system

import (
	"FCSoftRealTimeMES/Server/global"
	"FCSoftRealTimeMES/Server/model/system"
	"strings"
)

type ApiService struct{}

var ApiServiceApp = new(ApiService)

func (apiService *ApiService) GetApiGroups() (groups []string, groupApiMap map[string]string, err error) {
	var apis []system.SysApi
	//从数据库中查询所有记录，并将结果自动填充到 apis 这个切片中
	err = global.DB.Find(&apis).Error
	if err != nil {
		return
	}
	groupApiMap = make(map[string]string, 0)
	for i := range apis {
		pathArr := strings.Split(apis[i].Path, "/")
		newGroup := true
		for i2 := range groups {
			if groups[i2] == apis[i].ApiGroup {
				newGroup = false
			}
		}
		if newGroup {
			groups = append(groups, apis[i].ApiGroup)
		}
		groupApiMap[pathArr[1]] = apis[1].ApiGroup
	}
	return
}
