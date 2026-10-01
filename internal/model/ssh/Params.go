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
