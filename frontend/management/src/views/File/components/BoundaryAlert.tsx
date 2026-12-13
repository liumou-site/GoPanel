/**
 * 文件管理边界说明
 *
 * 文件管理默认访问安装目录下的 data/store（应用商店安装持久化目录），
 * 不再默认暴露面板配置、证书、数据库等运行期数据；不能越界访问其他路径
 * （含符号链接逃逸）。data/store 同时是强制白名单：即使通过
 * [filemanager] root 把主根指向其他目录（如 /etc/caddy），商店应用目录
 * 仍可经路径栏「根目录」下拉切换。面板配置文件本身受写保护，仅能登录
 * 宿主机 shell 修改。
 */
import { Alert } from "antd";

export default function BoundaryAlert() {
  return (
    <Alert
      type="info"
      showIcon
      style={{ marginBottom: 16 }}
      title="文件管理范围与配置文件保护"
      description={
        <>
          默认仅能访问安装目录下的
          data/store（应用商店安装目录），不能越界访问其他路径。data/store
          同时是强制白名单：即使通过 [filemanager] root
          把主根指向其他目录（如系统级中间件配置
          /etc/caddy），应用目录也始终可访问（路径栏「根目录」下拉可切换）。面板配置文件
          config.toml 受写保护：不能经文件管理或网页端修改，仅可在宿主机 shell
          中编辑（主机终端白名单等安全参数都在其中）。
        </>
      }
    />
  );
}
