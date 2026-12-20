package httperr

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"syscall"
	"unicode/utf8"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

var (
	// urlPathPattern 保留协议与主机，去掉具体路径，避免泄露内部接口地址。
	urlPathPattern = regexp.MustCompile(`(https?://[^/\s"']+)[^\s"']*`)
	// unixSocketPattern 去掉 Unix socket 的实际路径。
	unixSocketPattern = regexp.MustCompile(`unix://[^\s"']+`)
	// unixPathPattern 去掉绝对路径（保留前置分隔符 / 标点）。
	unixPathPattern = regexp.MustCompile(`(^|[\s"'=(,])/[^\s"'=:,;()\[\]{}]+`)
	// fileURLPattern 去掉 file:// 的本地实际路径。
	fileURLPattern = regexp.MustCompile(`file://[^\s"']+`)
	// winPathPattern 去掉 Windows 绝对路径。
	winPathPattern = regexp.MustCompile("[A-Za-z]:\\\\[^\\s\"'`,;:()]+")
	// multiSpacePattern 折叠换行与连续空白。
	multiSpacePattern = regexp.MustCompile(`\s+`)
)

// Reason 返回可展示且已脱敏的错误原因；错误为空时返回空串。
func Reason(err error) string {
	if err == nil {
		return ""
	}
	if reason, ok := codedReason(err); ok {
		return reason
	}
	if reason, ok := contextReason(err); ok {
		return reason
	}
	if reason, ok := pathReason(err); ok {
		return reason
	}
	if reason, ok := networkReason(err); ok {
		return reason
	}
	if reason, ok := syscallReason(err); ok {
		return reason
	}
	return textReason(err.Error())
}

func codedReason(err error) (string, bool) {
	var coded *berrors.Error
	if !errors.As(err, &coded) || coded == nil {
		return "", false
	}
	if coded.Code == berrors.CodeInternal {
		msg := strings.TrimSpace(coded.Message)
		if msg == "" {
			msg = coded.Code.Describe()
		}
		if cause := Describe(coded.Cause); cause != "" && !strings.Contains(msg, cause) {
			msg += ": " + cause
		}
		return sanitize(msg), true
	}
	return sanitize(coded.Error()), true
}

func contextReason(err error) (string, bool) {
	if errors.Is(err, context.DeadlineExceeded) {
		return "请求超时", true
	}
	if errors.Is(err, context.Canceled) {
		return "操作已取消", true
	}
	return "", false
}

func pathReason(err error) (string, bool) {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErrorReason(pathErr.Op, pathErr.Err), true
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) {
		return pathErrorReason(linkErr.Op, linkErr.Err), true
	}
	return "", false
}

func networkReason(err error) (string, bool) {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "网络请求超时", true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		cause := Describe(urlErr.Err)
		if cause == "" {
			cause = "无法连接目标地址"
		}
		return sanitize("网络请求失败: " + cause), true
	}
	return "", false
}

func syscallReason(err error) (string, bool) {
	switch {
	case errors.Is(err, os.ErrPermission), errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return "权限不足", true
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOENT):
		return "文件或目录不存在", true
	case errors.Is(err, os.ErrExist), errors.Is(err, syscall.EEXIST):
		return "目标已存在", true
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return "磁盘空间不足", true
	case errors.Is(err, syscall.EROFS):
		return "目标文件系统为只读", true
	case errors.Is(err, syscall.EISDIR):
		return "目标是目录", true
	case errors.Is(err, syscall.ENOTDIR):
		return "路径中的某一级不是目录", true
	case errors.Is(err, syscall.EBUSY):
		return "资源正在被使用", true
	case errors.Is(err, syscall.ECONNREFUSED):
		return "连接被拒绝", true
	case errors.Is(err, syscall.ECONNRESET):
		return "连接被重置", true
	}
	return "", false
}

// Describe 是 Reason 的别名，语义上用于描述底层错误原因。
func Describe(err error) string { return Reason(err) }

func pathErrorReason(op string, cause error) string {
	action := mapPathOp(op)
	reason := describeErrno(cause)
	switch {
	case action == "" && reason == "":
		return "文件操作失败"
	case action == "":
		return reason
	case reason == "":
		return action + "失败"
	default:
		return action + "失败: " + reason
	}
}

func mapPathOp(op string) string {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "open":
		return "打开文件或目录"
	case "read":
		return "读取文件"
	case "write":
		return "写入文件"
	case "close":
		return "关闭文件"
	case "remove", "unlink":
		return "删除文件"
	case "rename", "renameat":
		return "重命名文件"
	case "mkdir", "mkdirat":
		return "创建目录"
	case "rmdir":
		return "删除目录"
	case "stat", "lstat", "fstat":
		return "读取文件信息"
	case "readlink":
		return "读取链接"
	case "chmod", "fchmod":
		return "修改文件权限"
	case "chown", "lchown", "fchown":
		return "修改文件属主"
	case "symlink", "link":
		return "创建链接"
	case "truncate":
		return "截断文件"
	case "chdir":
		return "切换目录"
	default:
		return ""
	}
}

func describeErrno(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, os.ErrPermission), errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return "权限不足"
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOENT):
		return "文件或目录不存在"
	case errors.Is(err, os.ErrExist), errors.Is(err, syscall.EEXIST):
		return "目标已存在"
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return "磁盘空间不足"
	case errors.Is(err, syscall.EROFS):
		return "目标文件系统为只读"
	case errors.Is(err, syscall.EISDIR):
		return "目标是目录"
	case errors.Is(err, syscall.ENOTDIR):
		return "路径中的某一级不是目录"
	case errors.Is(err, syscall.EBUSY):
		return "资源正在被使用"
	case errors.Is(err, syscall.ELOOP):
		return "符号链接层级过多"
	case errors.Is(err, syscall.ENAMETOOLONG):
		return "路径过长"
	default:
		return sanitize(err.Error())
	}
}

func sanitize(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	text = unixSocketPattern.ReplaceAllString(text, "unix://<套接字>")
	text = fileURLPattern.ReplaceAllString(text, "file://<路径>")
	text = urlPathPattern.ReplaceAllString(text, "${1}")
	text = winPathPattern.ReplaceAllString(text, "<路径>")
	text = unixPathPattern.ReplaceAllString(text, "${1}<路径>")
	text = multiSpacePattern.ReplaceAllString(text, " ")
	text = strings.TrimSpace(text)
	const maxRunes = 300
	if utf8.RuneCountInString(text) > maxRunes {
		runes := []rune(text)
		text = string(runes[:maxRunes]) + "…"
	}
	return text
}
