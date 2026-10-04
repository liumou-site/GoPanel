/**
 * 文件管理边界说明
 *
 * 文件管理默认访问站点 Web 服务（NGINX / OpenResty / Caddy）的配置目录，
 * 未检测到中间件时回退 GoPanel 自身配置目录；不能越界访问其他路径（含符号
 * 链接逃逸）。面板配置文件本身受写保护，仅能登录宿主机 shell 修改
 * （config.toml [filemanager] root 可调整边界）。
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
          默认仅能访问站点 Web 服务（NGINX / OpenResty /
          Caddy）的配置目录，可直接查看和修改 Caddyfile、*.conf
          等站点配置文件（路径见上方路径栏）；未检测到中间件时回退 GoPanel
          自身配置目录，不能越界访问其他路径。如需调整范围，登录宿主机 shell
          修改配置文件 [filemanager] root 并重启面板。面板配置文件 config.toml
          受写保护：不能经文件管理或网页端修改，仅可在宿主机 shell
          中编辑（主机终端白名单等安全参数都在其中）。
        </>
      }
    />
  );
}
