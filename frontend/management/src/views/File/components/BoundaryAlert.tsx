/**
 * 文件管理边界说明
 *
 * 文件管理默认访问面板工作目录（安装目录）：涵盖已安装应用（data/store）、
 * 面板托管的中间件配置（data/caddy 等）与面板自身配置；不能越界访问其他
 * 路径（含符号链接逃逸）。商店应用安装持久化目录（data/store）为强制白名单
 * （路径栏「根目录」下拉可切换）。系统级安装的中间件配置目录（如 /etc/caddy）
 * 可经 config.toml [filemanager] root 放开。面板配置文件本身受写保护，
 * 仅能登录宿主机 shell 修改。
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
          默认仅能访问面板工作目录（安装目录，路径见上方路径栏）：涵盖已安装应用（data/store）、面板托管的中间件配置（data/caddy
          等）与面板自身配置，不能越界访问其他路径。商店应用安装持久化目录（data/store）为强制白名单：即使通过
          [filemanager] root 把范围收窄到其他目录（如系统级中间件配置
          /etc/caddy），应用目录也始终可访问（路径栏「根目录」下拉可切换）。面板配置文件
          config.toml 受写保护：不能经文件管理或网页端修改，仅可在宿主机 shell
          中编辑（主机终端白名单等安全参数都在其中）。
        </>
      }
    />
  );
}
