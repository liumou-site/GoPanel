// notify.go SSHFS 挂载事件接入站内通知系统（通知中心）。
//
// 发布口径（与节点管理的「状态变化」口径对齐，只报用户不在场发生的事）：
//   - 开机自动挂载成功 → info；
//   - 开机检查未挂载 → warn（原因即消息正文：主机不通 / 认证失败 /
//     远程目录不存在等——这正是「挂载列表显示原因」之外的主动触达）；
//   - 手动挂载 / 卸载（含失败）不推：结果已在操作响应与列表里，
//     「自己点的操作自己收通知」是噪音。
package sshfs

import (
	"fmt"

	notifysvc "cnb.cool/liumou178/GoPanel/internal/service/notify"
)

// publishSSHFSNotify 站内通知发布（包级变量供单测替换）。
var publishSSHFSNotify = func(level, title, content string) {
	notifysvc.Svc.Publish(level, title, content)
}

// notifyBootMounted 开机自动挂载成功
func notifyBootMounted(name, mountPoint string) {
	publishSSHFSNotify(`info`,
		fmt.Sprintf(`SSHFS 挂载已恢复：%s`, name),
		fmt.Sprintf(`开机检查通过，%s 已自动挂载到 %s。`, name, mountPoint))
}

// notifyBootSkipped 开机检查未挂载（reason 为分步检查的中文原因）
func notifyBootSkipped(name, reason string) {
	publishSSHFSNotify(`warn`,
		fmt.Sprintf(`SSHFS 挂载未恢复：%s`, name),
		fmt.Sprintf(`开机检查未通过，本次未挂载。原因：%s（可在「SSH 管理 → SSHFS 挂载」中查看详情或手动重试）。`, reason))
}
