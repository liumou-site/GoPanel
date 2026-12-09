// store_package.go 原生包应用（type = package）的包管理器底座。
// 只做本地包操作：dpkg -i / rpm -Uvh 安装，dpkg -r / rpm -e 卸载，
// dpkg-query / rpm -q 查询版本。不解析依赖、不联网补装依赖。
package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// storePackageMetaFile 原生包安装元数据（包自带单元名 / 格式 / 包名）。
// 落盘在工作目录，供状态探测、详情、启停与卸载读取，无需回查商店描述。
const storePackageMetaFile = `package.meta`

// storePackageSelectFormat 按 types 声明顺序选择第一个本机可用的包格式。
func storePackageSelectFormat(types []string) (string, error) {
	for _, format := range types {
		if strings.Compare(gcsexec.LookPath(storePackageManager(format)), ``) != 0 {
			return format, nil
		}
	}
	return ``, fmt.Errorf(`本机未找到应用声明的包管理器（支持 deb: dpkg / rpm: rpm），应用声明的类型：%s`,
		strings.Join(types, ` / `))
}

// storePackageRequireRoot 原生包安装 / 卸载必须 root。
func storePackageRequireRoot() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf(`原生包应用安装 / 卸载需要以 root 运行面板`)
	}
	return nil
}

// storePackageInstallArgs 本地安装包命令（不经 shell，参数数组直传）。
func storePackageInstallArgs(format, file string) []string {
	if strings.Compare(format, PackageFormatRpm) == 0 {
		return []string{`rpm`, `-Uvh`, file}
	}
	return []string{`dpkg`, `-i`, file}
}

// storePackageUninstallArgs 卸载命令（保留包自带 unit 与配置文件）。
func storePackageUninstallArgs(format, name string) []string {
	if strings.Compare(format, PackageFormatRpm) == 0 {
		return []string{`rpm`, `-e`, name}
	}
	return []string{`dpkg`, `-r`, name}
}

// storePackageVersionArgs 版本查询命令。
func storePackageVersionArgs(format, name string) []string {
	if strings.Compare(format, PackageFormatRpm) == 0 {
		return []string{`rpm`, `-q`, `--qf`, `%{VERSION}-%{RELEASE}`, name}
	}
	return []string{`dpkg-query`, `-W`, `-f=${Version}`, name}
}

// storePackageRun 执行命令并把输出写入任务日志（失败时带截断输出定位依赖问题）。
func storePackageRun(ctx context.Context, r *tasksvc.Runner, argv []string) error {
	if len(argv) == 0 {
		return fmt.Errorf(`包管理器命令为空`)
	}
	var res struct {
		Output string
		Err    error
	}
	if r != nil {
		execRes := r.Exec(ctx, storeExtractTimeout, argv[0], argv[1:]...)
		res.Output, res.Err = execRes.Output, execRes.Err
	} else {
		execRes := gcsexec.Run(storeExtractTimeout, argv[0], argv[1:]...)
		res.Output, res.Err = execRes.Output, execRes.Err
	}
	if res.Err != nil {
		return fmt.Errorf(`%s 失败: %s`, strings.Join(argv, ` `),
			firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
	}
	if out := strings.TrimSpace(res.Output); strings.Compare(out, ``) != 0 && r != nil {
		for _, line := range splitStoreLogLines(out) {
			r.Logf(`%s`, line)
		}
	}
	return nil
}

// storePackageWriteMeta 落盘原生包元数据（安装成功前写，供后续生命周期读取）。
func storePackageWriteMeta(workDir string, plan *StorePackagePlan) error {
	if plan == nil {
		return fmt.Errorf(`缺少原生包安装计划，无法写入元数据`)
	}
	content := fmt.Sprintf("service=%s\nformat=%s\nname=%s\n", plan.Service, plan.Format, plan.Name)
	// #nosec G306 -- 元数据不含敏感信息，按应用目录惯例 0644
	return os.WriteFile(filepath.Join(workDir, storePackageMetaFile), []byte(content), 0o644)
}

// storePackageReadMeta 读取原生包元数据；文件不存在返回空结构（向下兼容）。
func storePackageReadMeta(workDir string) *StorePackagePlan {
	out := &StorePackagePlan{WorkDir: workDir}
	content, err := os.ReadFile(filepath.Join(workDir, storePackageMetaFile)) // #nosec G304 -- workDir 为面板工作目录内路径
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(content), "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), `=`, 2)
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case `service`:
			out.Service = parts[1]
		case `format`:
			out.Format = parts[1]
		case `name`:
			out.Name = parts[1]
		}
	}
	return out
}

// storePackageCurrentVersion 查询已安装包版本；查询失败返回空串（不阻断状态探测）。
// 用 gcsexec 直连执行，调用方无需构造 Runner（状态探测常在 HTTP 请求线程）。
func storePackageCurrentVersion(format, name string) string {
	if strings.Compare(format, ``) == 0 || strings.Compare(name, ``) == 0 {
		return ``
	}
	if strings.Compare(gcsexec.LookPath(storePackageManager(format)), ``) == 0 {
		return ``
	}
	argv := storePackageVersionArgs(format, name)
	res := gcsexec.Run(storeExtractTimeout, argv[0], argv[1:]...)
	if res.Err != nil {
		return ``
	}
	return strings.TrimSpace(res.Output)
}
