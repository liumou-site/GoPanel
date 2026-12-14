package nerdctlapi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// archiveRootSkip 是容器根目录下不可复制的伪文件系统；nerdctl cp 复制
// 整个根目录时会在 /proc 等挂载点触发权限错误，因此单独跳过并保留空目录。
var archiveRootSkip = map[string]bool{
	`proc`: true, `sys`: true, `dev`: true, `run`: true,
}

// copyArchiveRoot 逐项复制根目录，避开 /proc 等伪文件系统。
// nerdctl cp 一次复制 container:/. 会在 /proc/sys 上失败，不能直接使用。
func copyArchiveRoot(ctx context.Context, ref, dst string) error {
	out, err := runTimeout(ctx, archiveCopyTimeout, `exec`, ref, `ls`, `-1A`, `/`)
	if err != nil {
		// 停止容器不能 exec，此时 rootfs 中的 /proc 等挂载点已卸载，
		// 可以直接整根复制；运行中容器若走整根复制会被 /proc 权限挡住。
		if _, cpErr := runTimeout(ctx, archiveCopyTimeout, `cp`, ref+`:/.`, dst); cpErr != nil {
			return fmt.Errorf(`读取容器根目录失败: exec: %v; cp: %w`, err, cpErr)
		}
		return nil
	}
	for _, raw := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(raw)
		if strings.Compare(name, ``) == 0 || strings.Compare(name, `.`) == 0 || strings.Compare(name, `..`) == 0 {
			continue
		}
		if strings.ContainsAny(name, "/\x00") {
			continue
		}
		dest := filepath.Join(dst, name)
		if archiveRootSkip[name] {
			// #nosec G703 -- name 已校验不含分隔符与 NUL，dest 固定在 dst 下。
			if err := os.MkdirAll(dest, archiveDefaultDirMode); err != nil {
				return err
			}
			continue
		}
		if _, err := runTimeout(ctx, archiveCopyTimeout, `cp`, ref+`:/`+name, dst); err != nil {
			return fmt.Errorf(`复制容器根目录项 %s 失败: %w`, name, err)
		}
	}
	return nil
}
