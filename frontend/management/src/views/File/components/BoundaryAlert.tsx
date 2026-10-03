/**
 * 文件管理边界说明
 *
 * 文件管理默认只能访问 GoPanel 自身配置目录（config.toml 所在目录），
 * 不能越界访问其他路径（含符号链接逃逸）；面板配置文件本身受写保护，
 * 仅能登录宿主机 shell 修改（config.toml [filemanager] root 可调整边界）。
 */
import { Alert } from "antd";

export default function BoundaryAlert() {
  return (
    <Alert
      type="info"
      showIcon
      style={{ marginBottom: 16 }}
      message="文件管理范围与配置文件保护"
      description={
        <>
          默认仅能访问 GoPanel
          自身配置目录（路径见上方路径栏），不能越界访问其他路径。
          如需扩大范围，登录宿主机 shell 修改配置文件 [filemanager] root
          并重启面板。 面板配置文件 config.toml
          受写保护：不能经文件管理或网页端修改，仅可在宿主机 shell
          中编辑（主机终端白名单等安全参数都在其中）。
        </>
      }
    />
  );
}
