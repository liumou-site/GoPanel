package httperr

import "strings"

func textReason(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "未知错误"
	}
	low := strings.ToLower(raw)
	if reason, ok := runtimeTextReason(low); ok {
		return reason
	}
	if reason, ok := osTextReason(raw, low); ok {
		return reason
	}
	return sanitize(raw)
}

func runtimeTextReason(low string) (string, bool) {
	switch {
	case strings.Contains(low, "cannot connect to the docker daemon"),
		strings.Contains(low, "is the docker daemon running"):
		return "Docker 引擎不可达（daemon 未运行或套接字不可访问）", true
	case strings.Contains(low, "no such container"):
		return "容器不存在", true
	case strings.Contains(low, "no such image"), strings.Contains(low, "image not found"):
		return "镜像不存在", true
	case strings.Contains(low, "no such network"):
		return "容器网络不存在", true
	case strings.Contains(low, "no such volume"):
		return "容器卷不存在", true
	case strings.Contains(low, "network is unreachable"):
		return "网络不可达", true
	case strings.Contains(low, "no route to host"):
		return "无法路由到目标主机", true
	case strings.Contains(low, "connection refused"):
		return "连接被拒绝", true
	case strings.Contains(low, "connection reset"):
		return "连接被重置", true
	case strings.Contains(low, "i/o timeout"), strings.Contains(low, "deadline exceeded"), strings.Contains(low, "timeout"):
		return "请求超时", true
	case strings.Contains(low, "no such host"), strings.Contains(low, "name or service not known"), strings.Contains(low, "temporary failure in name resolution"):
		return "域名解析失败", true
	}
	return "", false
}

func osTextReason(raw, low string) (string, bool) {
	switch {
	case strings.Contains(low, "database is locked"), strings.Contains(low, "database table is locked"):
		return "数据库被锁定，请稍后重试", true
	case strings.Contains(low, "database is closed"):
		return "数据库连接已关闭", true
	case strings.Contains(low, "unique constraint"), strings.Contains(low, "duplicate entry"), strings.Contains(low, "constraint failed"):
		return sanitize("数据约束冲突: " + raw), true
	case strings.Contains(low, "no such table"), strings.Contains(low, "no such column"):
		return sanitize("数据库结构异常: " + raw), true
	case strings.Contains(low, "unexpected eof"), low == "eof", strings.Contains(low, "connection closed"):
		return "连接意外中断", true
	case strings.Contains(low, "permission denied"):
		return "权限不足", true
	case strings.Contains(low, "no such file or directory"):
		return "文件或目录不存在", true
	case strings.Contains(low, "no space left on device"):
		return "磁盘空间不足", true
	case strings.Contains(low, "read-only file system"):
		return "目标文件系统为只读", true
	case strings.Contains(low, "invalid memory address"), strings.Contains(low, "nil pointer dereference"):
		return "程序处理异常（空指针）", true
	}
	return "", false
}
