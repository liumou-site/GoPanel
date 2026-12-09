// store_mount.go 挂载目录权限准备。
//
// 部分镜像以非 root 用户运行（例如 Vaultwarden 的 uid 10000、GoSpeedTest 的
// uid 10001），而面板创建的宿主目录属主是面板进程用户，容器内进程会因无写
// 权限而启动失败。应用可在 [[volumes]] 中按目录声明属主 / 属组，安装前由面板：
//   - 以 mkdir -p 语义补齐缺失的宿主机目录（无需用户提前创建）；
//   - 把目录属主调整为 uid:gid（含上一次安装留下的数据）。
//
// uid / gid 用字符串承载：既可以是数字 ID（如 "10001"），也可以是英文用户名 /
// 组名（如 "www-data"）。英文名称会在面板所在宿主机解析为数字 ID——名称必须
// 已存在，否则跳过并提示。声明只允许数字或英文（字母 / 数字 / 下划线 / 中划线，
// 不含其他特殊符号），解析阶段已校验。
//
// 挂载来源两种：应用描述 [[volumes]] 声明，或安装向导中用户提交的挂载配置
// （宿主机路径可改、可新增，见 store_apply_mounts.go）。相对路径基于应用工作
// 目录递归调整属主；宿主机绝对路径（用户选择的外部目录）由面板创建但仅调整
// 目录本身属主，不递归，避免误伤已存在的目录树。
package service

import (
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
)

// 挂载目录相关常量
const (
	// storeMountDirPerm 新建挂载目录权限
	storeMountDirPerm = 0o755
	// storeMountLogPrefix 挂载目录处理结果在安装日志中的前缀
	storeMountLogPrefix = `[挂载目录权限]`
	// storeMountWarningPrefix 挂载目录告警在安装日志中的前缀
	storeMountWarningPrefix = `[挂载目录权限] 警告: `
)

// StoreMountPlan 单个挂载目录的权限处理计划（随安装计划返回，供前端预览）
type StoreMountPlan struct {
	Host string `json:"host"` // 声明的挂载路径（原样展示）
	Dir  string `json:"dir"`  // 实际处理的宿主机绝对路径
	UID  string `json:"uid"`  // 声明的属主：数字 ID 或英文用户名（原样展示；空=不调整属主）
	GID  string `json:"gid"`  // 声明的属组：数字 ID 或英文组名（原样展示；空=缺省取 uid）

	// 已解析的数字 ID（执行时使用）：-1 表示该维度不调整（保留原值）
	uid int
	gid int
	// abs 是否为宿主机绝对路径挂载：创建目录但只 chown 目录本身（不递归）
	abs bool
}

// planStoreMounts 计算需要准备权限的挂载目录：取声明了属主 / 属组的相对路径
// （基于应用工作目录）与宿主机绝对路径，其余跳过并给出原因（未声明、越界路径、
// 名称在本机不存在）。绝对路径同样由面板创建（mkdir -p）并调整属主。
func planStoreMounts(mounts []StoreMount, workDir string) ([]StoreMountPlan, []string) {
	plans := make([]StoreMountPlan, 0, len(mounts))
	skipped := make([]string, 0)
	for _, mount := range mounts {
		uidRaw := strings.TrimSpace(mount.UID)
		gidRaw := strings.TrimSpace(mount.GID)
		if strings.Compare(uidRaw, ``) == 0 && strings.Compare(gidRaw, ``) == 0 {
			continue // 未声明属主 / 属组：目录保留面板用户属主（容器以 root 运行等场景）
		}
		host := strings.TrimSpace(mount.Host)
		if strings.Compare(host, ``) == 0 {
			continue
		}
		abs := filepath.IsAbs(host)
		dir := filepath.Clean(host)
		if !abs {
			dir = filepath.Clean(filepath.Join(workDir, host))
			if rel, err := filepath.Rel(workDir, dir); err != nil || strings.Compare(rel, `..`) == 0 || strings.HasPrefix(rel, `..`+string(os.PathSeparator)) {
				skipped = append(skipped, fmt.Sprintf(`挂载 %s 超出应用目录范围，已忽略`, host))
				continue
			}
		}
		uid, uidOK := resolveStoreOwnerID(uidRaw)
		if !uidOK {
			skipped = append(skipped, fmt.Sprintf(`挂载 %s 声明的属主 %q 无效或在本机不存在，已跳过属主调整`, host, uidRaw))
			continue
		}
		gid, gidOK := resolveStoreGroupID(gidRaw)
		if !gidOK {
			skipped = append(skipped, fmt.Sprintf(`挂载 %s 声明的属组 %q 无效或在本机不存在，已跳过属组调整`, host, gidRaw))
			continue
		}
		if gid < 0 && uid >= 0 {
			gid = uid // 未声明属组时缺省取 uid（保持 uid:uid 行为）
		}
		plans = append(plans, StoreMountPlan{Host: host, Dir: dir, UID: uidRaw, GID: gidRaw, uid: uid, gid: gid, abs: abs})
	}
	return plans, skipped
}

// resolveStoreOwnerID 把属主声明解析为数字 uid：纯数字返回自身，英文名称在
// 面板所在宿主机按用户名解析。空串返回 (-1, true) 表示不调整属主。
func resolveStoreOwnerID(raw string) (int, bool) {
	if strings.Compare(raw, ``) == 0 {
		return -1, true
	}
	if isStoreDigits(raw) {
		id, err := strconv.Atoi(raw)
		if err != nil {
			return 0, false
		}
		return id, true
	}
	u, err := user.Lookup(raw)
	if err != nil {
		return 0, false
	}
	id, err := strconv.Atoi(u.Uid)
	if err != nil {
		return 0, false
	}
	return id, true
}

// resolveStoreGroupID 把属组声明解析为数字 gid：纯数字返回自身，英文名称在
// 面板所在宿主机按组名解析。空串返回 (-1, true) 表示不调整属组。
func resolveStoreGroupID(raw string) (int, bool) {
	if strings.Compare(raw, ``) == 0 {
		return -1, true
	}
	if isStoreDigits(raw) {
		id, err := strconv.Atoi(raw)
		if err != nil {
			return 0, false
		}
		return id, true
	}
	g, err := user.LookupGroup(raw)
	if err != nil {
		return 0, false
	}
	id, err := strconv.Atoi(g.Gid)
	if err != nil {
		return 0, false
	}
	return id, true
}

// storeOwnerPair 展示「属主:属组」文本（属组缺省时与属主一致）
func storeOwnerPair(uid, gid string) string {
	if strings.Compare(gid, ``) == 0 {
		return uid + `:` + uid
	}
	return uid + `:` + gid
}

// prepareStoreMountDirs 创建挂载目录并按 uid:gid 调整属主：相对路径递归调整
// 目录及内容；宿主机绝对路径只调整目录本身，防止误伤已有目录树。
// 返回处理日志与告警：权限调整失败不阻断安装（面板非 root 运行时给出可执行的手工命令）。
func prepareStoreMountDirs(plans []StoreMountPlan) ([]string, []string) {
	logs := make([]string, 0, len(plans))
	warnings := make([]string, 0)
	for _, plan := range plans {
		if err := ensureStoreMountPath(plan.Dir); err != nil {
			warnings = append(warnings, fmt.Sprintf(`准备挂载目录 %s 失败: %v`, plan.Host, err))
			continue
		}
		var chownErr error
		if plan.abs {
			chownErr = chownStoreMountDir(plan.Dir, plan.uid, plan.gid)
		} else {
			chownErr = chownStoreMountTree(plan.Dir, plan.uid, plan.gid)
		}
		if chownErr != nil {
			warnings = append(warnings, fmt.Sprintf(
				`调整挂载目录 %s 属主为 %s 失败: %v（面板需以 root 运行，或手动执行 chown -R %s %s）`,
				plan.Host, storeOwnerPair(plan.UID, plan.GID), chownErr, storeOwnerPair(plan.UID, plan.GID), plan.Host))
			continue
		}
		logs = append(logs, fmt.Sprintf(`挂载目录 %s 属主已设为 %s`, plan.Host, storeOwnerPair(plan.UID, plan.GID)))
	}
	return logs, warnings
}

// ensureStoreMountPath 确保挂载路径存在：目录挂载补齐目录，已存在的文件挂载保持原样
func ensureStoreMountPath(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.MkdirAll(path, storeMountDirPerm) // #nosec G301 -- 存储挂载目录 0755：需对浏览/下载服务可读
}

// chownStoreMountTree 递归调整挂载路径属主（目录含其内容，文件仅自身；符号链接不跟随）。
// uid / gid 传 -1 表示该维度保持原值不变（例如只声明了属组时保留原属主）。
// 仅用于应用工作目录内的相对路径挂载。
func chownStoreMountTree(dir string, uid, gid int) error {
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			// #nosec G122 -- 符号链接走 Lchown（改链接自身而非目标），不构成 TOCTOU 逃逸
			return os.Lchown(path, uid, gid)
		}
		// #nosec G122 -- 已排除符号链接条目，path 恒在 dir 子树内
		return os.Chown(path, uid, gid)
	})
}

// chownStoreMountDir 仅调整宿主机目录本身的属主（不递归）。
// 用于用户选择的宿主机绝对路径挂载：目录可能指向已存在的系统路径，
// 递归调整会误伤其中的既有文件，因此只改目录本身。
func chownStoreMountDir(dir string, uid, gid int) error {
	return os.Chown(dir, uid, gid)
}

// formatStoreMountLogs 汇总挂载目录处理结果（日志与告警一并回显到安装日志）
func formatStoreMountLogs(logs []string, warnings []string) string {
	if len(logs) == 0 && len(warnings) == 0 {
		return ``
	}
	lines := make([]string, 0, len(logs)+len(warnings))
	for _, line := range logs {
		lines = append(lines, storeMountLogPrefix+` `+line)
	}
	for _, line := range warnings {
		lines = append(lines, storeMountWarningPrefix+line)
	}
	return strings.Join(lines, "\n") + "\n"
}
