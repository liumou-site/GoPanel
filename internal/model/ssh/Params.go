// Params.go SSH 管理域的内部传参（函数之间调用使用）。
package ssh

import "time"

// LoginQuery 登录日志查询条件。
type LoginQuery struct {
	Keyword string    // 用户名 / IP 关键字
	Success string    // 空=全部，Y=成功，N=失败
	Source  string    // 全部 / secure / auth / wtmp
	Since   time.Time // 起始时间（零值不限制）
	Page    int       // 页
	Size    int       // 大小
}

// PersistKeyPairParams 私钥 + 公钥落盘参数（atomic 写入，私钥 600 / 公钥 644）。
type PersistKeyPairParams struct {
	Home string // 目标用户家目录
	Name string // 私钥文件名
	Priv string // 私钥 PEM 文本
	Pub  string // 公钥文本（空则仅写私钥）
	UID  int    // 属主 uid（<0 跳过 chown）
	GID  int    // 属主 gid（<0 跳过 chown）
}
