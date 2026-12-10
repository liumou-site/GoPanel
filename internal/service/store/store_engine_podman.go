// store_engine_podman.go Podman 静态包的安装期配置初始化。
//
// 官方 Podman 发行包由各 Linux 发行版维护，商店里用的是自包含的静态归档
// （podman + conmon / crun / netavark 等依赖都在归档内）。静态归档解压在
// 应用工作目录，直接运行会找不到系统路径下的 helper，因此这里生成三份独立
// 配置，由应用的 systemd 单元通过 CONTAINERS_* 环境变量指向它们：
//   - containers.conf：helper_binaries_dir / conmon_path 指到解压目录；
//   - storage.conf：overlay 的 mount_program 指到解压出来的 fuse-overlayfs；
//   - registries.conf：把面板镜像池写成 docker.io 的 registry.mirror。
package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// storePodmanBinSuffix 静态归档里 podman 可执行文件的固定相对后缀。
// 归档根目录带架构名（podman-linux-amd64），因此只按后缀切出根目录。
const storePodmanBinSuffix = `/usr/local/bin/podman`

// storeEngineMirrorPodman 生成 Podman 静态包的运行配置，并写入镜像加速。
// 镜像池为空时仍生成 helper / storage 配置：这是服务能正常启动的前提。
func storeEngineMirrorPodman(tc *storeTaskContext, r *tasksvc.Runner, mirrors []string) error {
	bin := tc.plan.Binary
	if bin == nil {
		return fmt.Errorf(`Podman 镜像加速仅支持二进制安装形态（缺少 [binary] 安装计划）`)
	}
	rootRel, err := storePodmanRootRel(bin.BinaryPath)
	if err != nil {
		return err
	}
	rootAbs := filepath.Join(bin.WorkDir, filepath.FromSlash(rootRel))
	confDir := filepath.Join(bin.WorkDir, `gopanel`)
	if err = os.MkdirAll(confDir, 0o750); err != nil {
		return fmt.Errorf(`创建 Podman 配置目录失败: %w`, err)
	}
	containers := storePodmanContainersConf(rootAbs)
	storage := storePodmanStorageConf(rootAbs)
	registries := storePodmanRegistriesConf(mirrors)
	if err = storeWriteEngineFile(filepath.Join(confDir, `containers.conf`), containers); err != nil {
		return err
	}
	if err = storeWriteEngineFile(filepath.Join(confDir, `storage.conf`), storage); err != nil {
		return err
	}
	if err = storeWriteEngineFile(filepath.Join(confDir, `registries.conf`), registries); err != nil {
		return err
	}
	if len(mirrors) == 0 {
		r.Logf(`面板镜像池为空，Podman 仅生成运行配置（镜像拉取直连）`)
	} else {
		r.Logf(`Podman 镜像加速已初始化：%s`, strings.Join(mirrors, `、`))
	}
	r.Logf(`Podman 独立配置已落盘：%s`, confDir)
	return nil
}

// storePodmanRootRel 从归档内的可执行文件路径切出归档根目录。
func storePodmanRootRel(binaryPath string) (string, error) {
	slash := filepath.ToSlash(strings.TrimSpace(binaryPath))
	if !strings.HasSuffix(slash, storePodmanBinSuffix) {
		return ``, fmt.Errorf(`Podman 二进制路径不符合静态归档布局（应以 %s 结尾）：%s`, storePodmanBinSuffix, binaryPath)
	}
	root := strings.TrimSuffix(slash, storePodmanBinSuffix)
	if strings.Compare(root, ``) == 0 || strings.Contains(root, `..`) {
		return ``, fmt.Errorf(`Podman 归档根目录不合法：%s`, binaryPath)
	}
	return root, nil
}

// storePodmanContainersConf 生成 containers.conf：helper 与 conmon 都指到解压目录，
// 不依赖宿主是否另外装了 Podman 依赖。
func storePodmanContainersConf(rootAbs string) string {
	helperDir := filepath.Join(rootAbs, `usr/local/lib/podman`)
	binDir := filepath.Join(rootAbs, `usr/local/bin`)
	conmon := filepath.Join(helperDir, `conmon`)
	return fmt.Sprintf(`# 由 GoPanel 安装时生成，供应用工作目录内的静态 Podman 使用。
[engine]
cgroup_manager = "cgroupfs"
events_logger = "file"
helper_binaries_dir = [%s, %s]
conmon_path = [%s]
`, strconv.Quote(helperDir), strconv.Quote(binDir), strconv.Quote(conmon))
}

// storePodmanStorageConf 生成 storage.conf：overlay 的 fuse-overlayfs 使用解压目录里的版本。
func storePodmanStorageConf(rootAbs string) string {
	mountProgram := filepath.Join(rootAbs, `usr/local/bin/fuse-overlayfs`)
	return fmt.Sprintf(`# 由 GoPanel 安装时生成，供应用工作目录内的静态 Podman 使用。
[storage]
driver = "overlay"
runroot = "/run/containers/storage"
graphroot = "/var/lib/containers/storage"

[storage.options.overlay]
mount_program = %s
ignore_chown_errors = "true"
`, strconv.Quote(mountProgram))
}

// storePodmanRegistriesConf 生成 registries.conf，把面板镜像池挂到 docker.io 下。
// 镜像池为空时只保留 unqualified-search-registries，显式 docker.io 镜像仍可直连。
func storePodmanRegistriesConf(mirrors []string) string {
	var b strings.Builder
	b.WriteString("# 由 GoPanel 安装时生成：Docker Hub 镜像加速来自面板镜像池。\n")
	b.WriteString("unqualified-search-registries = [\"docker.io\", \"quay.io\", \"ghcr.io\"]\n")
	if len(mirrors) == 0 {
		return b.String()
	}
	b.WriteString("\n[[registry]]\n")
	b.WriteString("prefix = \"docker.io\"\n")
	b.WriteString("location = \"docker.io\"\n")
	for _, mirror := range mirrors {
		b.WriteString("\n[[registry.mirror]]\n")
		b.WriteString("location = ")
		b.WriteString(strconv.Quote(mirror))
		b.WriteString("\n")
	}
	return b.String()
}

// storeWriteEngineFile 原子写引擎配置文件：先写同目录临时文件再 rename，
// 避免安装中途失败留下半截配置。
func storeWriteEngineFile(path, content string) error {
	tmp := path + `.gopanel.tmp`
	if err := os.WriteFile(tmp, []byte(content), 0o640); err != nil { // #nosec G306 -- 配置不含密钥，0600 会妨碍同机静态 Podman 读取
		return fmt.Errorf(`写入 %s 失败: %w`, path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf(`替换 %s 失败: %w`, path, err)
	}
	logger.Info(`容器引擎安装配置已写入`, zap.String(`path`, path))
	return nil
}
