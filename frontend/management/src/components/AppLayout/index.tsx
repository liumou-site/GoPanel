/** 主布局 — 液态玻璃：背景光斑 + 悬浮玻璃头部 + 玻璃侧栏 + 玻璃内容区 */
import { useEffect, useMemo, useState } from "react";
import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { Breadcrumb, Layout, Menu } from "antd";
import { useAuth } from "@/context/AuthContext";
import { useTheme } from "@/context/ThemeContext";
import { menuTree } from "@/router/menu";
import HeaderBar from "./HeaderBar";
import BackgroundLayer from "@/components/BackgroundLayer";
import SettingDrawer from "./SettingDrawer";
import { NodeBanner } from "@/components/NodeSwitcher";
import { useSelectDropdownFix } from "@/hooks/useSelectDropdownFix";

import { resolveActiveGroup, resolveCrumbs, toAntdItems } from "./nav";

const { Header, Sider, Content, Footer } = Layout;

export default function AppLayout() {
  const navigate = useNavigate();
  const location = useLocation();
  const { settings } = useTheme();
  const { logout } = useAuth();
  const [collapsed, setCollapsed] = useState(false);
  useSelectDropdownFix();

  const activeGroup = useMemo(
    () => resolveActiveGroup(location.pathname),
    [location.pathname],
  );
  const [openKeys, setOpenKeys] = useState<string[]>([activeGroup]);
  const menuItems = useMemo(() => toAntdItems(menuTree), []);
  const crumbs = useMemo(
    () => resolveCrumbs(location.pathname),
    [location.pathname],
  );

  useEffect(() => {
    setOpenKeys((prev) =>
      prev.includes(activeGroup) ? prev : [...prev, activeGroup],
    );
  }, [activeGroup]);

  return (
    <Layout className="gpt-shell">
      <BackgroundLayer />
      <div className="gpt-header-wrap">
        <Header className="gpt-header glass glass-sheen">
          <HeaderBar
            collapsed={collapsed}
            onToggleCollapse={() => setCollapsed(!collapsed)}
            onGoHome={() => navigate("/dashboard/index")}
            onNavigate={(key) =>
              key === "logout" ? logout() : navigate(`/user/${key}`)
            }
          />
        </Header>
      </div>
      <Layout className="gpt-body">
        <Sider
          className="gpt-sider"
          collapsible
          collapsed={collapsed}
          onCollapse={setCollapsed}
          width={232}
          theme="dark"
          trigger={null}
        >
          <Menu
            mode="inline"
            items={menuItems}
            selectedKeys={[location.pathname]}
            openKeys={openKeys}
            onOpenChange={(keys) => setOpenKeys(keys as string[])}
            onClick={({ key }) => navigate(key)}
            style={{
              height: "calc(100vh - 100px)",
              overflowY: "auto",
              padding: 12,
            }}
          />
        </Sider>
        <Layout className="gpt-content">
          {settings.showBreadcrumb && crumbs.length > 0 && (
            <Breadcrumb
              items={crumbs.map((c, i) => ({ title: c, key: i }))}
              style={{ padding: "10px 4px 0", color: "var(--text-2)" }}
            />
          )}
          <Content className="gpt-content-inner" style={{ overflow: "auto" }}>
            <NodeBanner pathname={location.pathname} />
            <Outlet />
            {settings.showFooter && (
              <Footer className="gpt-footer">
                GoPanel 管理面板 © {new Date().getFullYear()}
              </Footer>
            )}
          </Content>
        </Layout>
      </Layout>
      <SettingDrawer />
    </Layout>
  );
}
