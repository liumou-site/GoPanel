// compose_dir_locate.go 编排项目目录的「宿主机绝对路径」查询。
//
// 用途：编排管理页点击「文件管理」时，把编排项目目录换算为文件管理器
// 可识别的绝对路径（前端再调 /manager/file/locate 换相对路径并跳转）。
//
// 与 compose_env_edit.go / compose_dir.go 的分工：
//   - compose_dir.go  读目录内容（服务端解析后直接返回条目）
//   - 本文件只返回目录路径（不做越界判定，判定交给文件管理域）
package container

import "strings"

// ComposeDirHost 返回编排项目 compose 文件所在目录的宿主机绝对路径。
// 未找到编排项目时返回空串（不视为错误，前端据此隐藏跳转入口）。
func (s *Service) ComposeDirHost(project string) (string, error) {
	return s.ComposeDirHostAt(project, ``)
}

// ComposeDirHostAt 返回指定引擎上编排项目 compose 文件所在目录的宿主机绝对路径。
func (s *Service) ComposeDirHostAt(project, endpoint string) (string, error) {
	if strings.Compare(project, ``) == 0 {
		return ``, nil
	}
	return s.composeDirHostAt(project, endpoint)
}
