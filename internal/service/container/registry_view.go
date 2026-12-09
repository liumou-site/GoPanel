// registry_view.go 镜像仓库落库实体到接口条目的转换。
package container

import (
	"strings"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
)

// newRegistryItem 落库实体转列表条目（密码不回传，仅以 HasAuth 描述）。
//
// 旧数据只有整体 status/message：整体成功可安全回填到两路；整体失败时
// 认证仓库无法判断是网络还是登录失败，网络状态保持未检测，登录状态记为失败。
func newRegistryItem(m *registrydata.Registry) *RegistryItem {
	networkStatus, networkMessage := m.NetworkStatus, m.NetworkMessage
	authStatus, authMessage := m.AuthStatus, m.AuthMessage
	if strings.Compare(networkStatus, ``) == 0 {
		switch m.Status {
		case registrydata.StatusSuccess:
			networkStatus, networkMessage = registrydata.StatusSuccess, m.Message
		case registrydata.StatusFail:
			if !m.Auth {
				networkStatus, networkMessage = registrydata.StatusFail, m.Message
			} else {
				networkStatus = registrydata.StatusUnknown
			}
		default:
			networkStatus = registrydata.StatusUnknown
		}
	}
	if !m.Auth {
		authStatus, authMessage = registrydata.StatusNotRequired, `匿名仓库，无需登录`
	} else if strings.Compare(authStatus, ``) == 0 {
		switch m.Status {
		case registrydata.StatusSuccess:
			authStatus, authMessage = registrydata.StatusSuccess, m.Message
		case registrydata.StatusFail:
			authStatus, authMessage = registrydata.StatusFail, m.Message
		default:
			authStatus = registrydata.StatusUnknown
		}
	}
	if strings.Compare(networkStatus, ``) == 0 {
		networkStatus = registrydata.StatusUnknown
	}
	if strings.Compare(authStatus, ``) == 0 {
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
