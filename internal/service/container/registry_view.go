// registry_view.go 镜像仓库落库实体到接口条目的转换。
package container

import (
	"strings"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
)

// newRegistryItem 落库实体转列表条目（密码不回传，仅以 HasAuth 描述）。
//
// 匿名仓库的登录状态恒为「无需登录」，不落库也不依赖历史检测结果。
func newRegistryItem(m *registrydata.Registry) *RegistryItem {
	networkStatus, networkMessage := m.NetworkStatus, m.NetworkMessage
	authStatus, authMessage := m.AuthStatus, m.AuthMessage
	if len(networkStatus) == 0 {
		networkStatus = registrydata.StatusUnknown
	}
	if !m.Auth {
		authStatus, authMessage = registrydata.StatusNotRequired, `匿名仓库，无需登录`
	} else if len(authStatus) == 0 {
		authStatus = registrydata.StatusUnknown
	}
	return &RegistryItem{
		Id:             m.Id,
		Name:           m.Name,
		URL:            m.URL,
		Protocol:       m.Protocol,
		Auth:           m.Auth,
		Username:       m.Username,
		HasAuth:        strings.Compare(m.Password, ``) != 0,
		NetworkStatus:  networkStatus,
		NetworkMessage: networkMessage,
		AuthStatus:     authStatus,
		AuthMessage:    authMessage,
		Created:        m.Created,
		Updated:        m.Updated,
	}
}
