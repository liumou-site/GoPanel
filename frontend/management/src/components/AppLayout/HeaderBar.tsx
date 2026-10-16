/** 头部栏：玻璃品牌 + 折叠开关 + 主题切换 + 用户下拉 */

import { Avatar, Dropdown, Typography } from "antd";
import {
  LockOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  MoonFilled,
  SettingOutlined,
  SunFilled,
  UserOutlined,
} from "@ant-design/icons";
import type { MenuProps } from "antd";
import { useAuth } from "@/context/AuthContext";
import { useTheme } from "@/context/ThemeContext";
import NotifyBell from "@/components/NotifyBell";
import { NodeSwitcher } from "@/components/NodeSwitcher";

interface HeaderBarProps {
  collapsed: boolean; /** 侧边栏是否已折叠（必填） */
  onToggleCollapse: () => void; /** 切换侧边栏折叠状态的回调（必填） */
  onGoHome: () => void; /** 点击品牌 Logo 返回首页的回调（必填） */
  onNavigate: (key: string) => void; /** 用户下拉菜单项点击导航回调（必填） */
}

/** 用户下拉菜单项 */
function buildUserMenu(): MenuProps["items"] {
  return [
    { key: "password", icon: <LockOutlined />, label: "修改密码" },
    { key: "settings", icon: <SettingOutlined />, label: "页面配置" },
    { type: "divider" },
    {
      key: "logout",
      icon: <LogoutOutlined />,
      label: "退出登录",
      danger: true,
    },
  ];
}

export default function HeaderBar({
  collapsed,
  onToggleCollapse,
  onGoHome,
  onNavigate,
}: HeaderBarProps) {
  const { userInfo } = useAuth();
  const { isDark, toggleTheme, setSettingPanelOpen } = useTheme();

  const handleUserMenu: MenuProps["onClick"] = ({ key }) => {
    if (key === "settings") {
      setSettingPanelOpen(true);
      return;
    }
    onNavigate(key);
  };

  return (
    <>
      <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
        <div className="gpt-brand" onClick={onGoHome}>
          <img
            className="gpt-brand-icon"
            src="/logo.png"
            alt="GoPanel"
            width={34}
            height={34}
          />
          <Typography.Text strong style={{ fontSize: 15 }}>
            GoPanel 管理面板
          </Typography.Text>
        </div>
        <button
          type="button"
          className="gpt-icon-button"
          onClick={onToggleCollapse}
          title={collapsed ? "展开菜单" : "收起菜单"}
          aria-label={collapsed ? "展开菜单" : "收起菜单"}
        >
          {collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
        </button>
      </div>
      <div className="gpt-header-actions">
        <NodeSwitcher />
        <NotifyBell />
        <button
          type="button"
          className="gpt-icon-button"
          onClick={toggleTheme}
          title={isDark ? "切换到浅色" : "切换到深色"}
          aria-label="切换主题"
        >
          {isDark ? <SunFilled /> : <MoonFilled />}
        </button>
        <button
          type="button"
          className="gpt-icon-button"
          onClick={() => setSettingPanelOpen(true)}
          title="页面配置"
          aria-label="页面配置"
        >
          <SettingOutlined />
        </button>
        <Dropdown
          menu={{ items: buildUserMenu(), onClick: handleUserMenu }}
          placement="bottomRight"
          getPopupContainer={() => document.body}
        >
          <button
            type="button"
            className="gpt-icon-button"
            title={userInfo.name || userInfo.username || "管理员"}
            aria-label="用户菜单"
          >
            <Avatar
              size="small"
              icon={<UserOutlined />}
              style={{ background: "transparent", color: "var(--text-1)" }}
            />
          </button>
        </Dropdown>
      </div>
    </>
  );
}
