package systemcheck

import "strings"

// toolcall.go 体检项的处理动作映射：把「该去哪儿处理」翻成面板内的功能入口。
//
// 为什么单独一层而不在每条判定里写死：同一个处理动作（如「清理日志」）会被
// 日志、容量、inode 三类体检项共同指向；动作一旦改名（菜单调整），
// 只在判定里各写一遍必然漏改。这里按类别集中映射，让「建议」与「可点的入口」
// 出自一处。
//
// 取舍：只给**面板确实提供**的入口，不编造路径。没有对应功能页的类别
// （swap / 时间同步 / RAID 等）留空 ToolCall —— 给一个点不通的按钮，
// 比不给更差。

// toolCallByCategory 类别 → 面板功能入口（纯路由，前端可直接 navigate）。
//
// 路由取值与前端菜单一致（见 frontend/management/src/router/menu.tsx）。
var toolCallByCategory = map[string]string{
	CategoryLog:    `/manager/operation-log`,
	CategoryFstab:  `/manager/file`,
	CategoryDisk:   `/manager/file`,
	CategoryInode:  `/manager/file`,
	CategoryDocker: `/manager/container`,
	CategoryBoot:   `/manager/file`,
}

// ToolCallAdvice 为需要处理的体检项补上「面板内可直达的动作」。
//
// 只对 error / warning 生效：ok 项无需处理，info 项多为提醒与自检，
// 都给按钮会把「必须处理」的信号稀释掉。已有 ToolCall 的不覆盖 ——
// 判定函数比类别更清楚该去哪个页面。带 Config（面板内可直接配置解决，
// 如日志上限）的项跳过：前端对这类项渲染「去配置」弹窗，一个项只给
// 一个主动作，配置入口比页面跳转更贴近「把它修好」。
func ToolCallAdvice(items []*Item) []*Item {
	for _, item := range items {
		if item == nil || strings.Compare(item.ToolCall, ``) != 0 || strings.Compare(item.Config, ``) != 0 {
			continue
		}
		if strings.Compare(item.Level, LevelError) != 0 && strings.Compare(item.Level, LevelWarning) != 0 {
			continue
		}
		if call, ok := toolCallByCategory[item.Category]; ok {
			item.ToolCall = call
		}
	}
	return items
}
