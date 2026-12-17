/** 主布局 — 液态玻璃：背景光斑 + 悬浮玻璃头部 + 玻璃侧栏 + 玻璃内容区 */
import { useEffect, useMemo, useRef, useState } from "react";
import { Link, Outlet, useLocation, useNavigate } from "react-router-dom";
import { Breadcrumb, Layout, Menu } from "antd";
import { useAuth } from "@/context/AuthContext";
import { useNode } from "@/context/NodeContext";
import { useTheme } from "@/context/ThemeContext";
import { menuTree } from "@/router/menu";
import HeaderBar from "./HeaderBar";
import BackgroundLayer from "@/components/BackgroundLayer";
import SettingDrawer from "./SettingDrawer";
import AiAssistant from "@/components/AiAssistant";
import { NodeBanner } from "@/components/NodeSwitcher";
import { useSelectDropdownFix } from "@/hooks/useSelectDropdownFix";

import {
  findGroupByPath,
  resolveActiveChildPath,
  resolveActiveGroup,
  resolveCrumbs,
  resolveGroupEntryPath,
  toAntdItems,
} from "./nav";

const { Header, Sider, Content, Footer } = Layout;

export default function AppLayout() {
  const navigate = useNavigate();
  const location = useLocation();
  const { settings } = useTheme();
  const { logout } = useAuth();
  const { current } = useNode();
  const [collapsed, setCollapsed] = useState(false);
  useSelectDropdownFix();

  // 切换受管节点后强制重挂载当前页面：
  // 资源域请求的 URL 前缀由拦截器按「当前节点」实时改写，但页面里的数据是
  // 挂载时拉的——不重挂载就会继续摆着上一个节点的列表（切了节点却像没生效）。
  // 用 key 重挂整棵路由子树是最省事且不漏页面的做法：所有页面的 hook、
  // 分页、筛选、WebSocket 都会按新节点重新初始化。
  const nodeKey = current?.uuid ?? "local";

  const activeGroupNode = useMemo(
    () => findGroupByPath(location.pathname),
    [location.pathname],
  );
  const activeGroup = useMemo(
    () => resolveActiveGroup(location.pathname),
    [location.pathname],
  );
  const activeChildPath = useMemo(
    () => resolveActiveChildPath(location.pathname, activeGroupNode),
    [location.pathname, activeGroupNode],
  );
  const menuItems = useMemo(() => toAntdItems(menuTree), []);
  const crumbs = useMemo(
    () => resolveCrumbs(location.pathname),
    [location.pathname],
  );
  const subnavItems = activeGroupNode?.children ?? [];

  // 记住每个一级分组最近访问的二级菜单，切回分组时回到上次页面。
  const lastPathByGroup = useRef<Record<string, string>>({});

  useEffect(() => {
    if (!activeGroupNode || !activeChildPath) return;
    lastPathByGroup.current[activeGroupNode.path] = activeChildPath;
  }, [activeGroupNode, activeChildPath]);

  function onSelectGroup(groupPath: string) {
    const group = menuTree.find((node) => node.path === groupPath);
    if (!group) return;
    const remembered = lastPathByGroup.current[group.path];
    const target =
      remembered && group.children?.some((c) => c.path === remembered)
        ? remembered
        : resolveGroupEntryPath(group.path);
    if (target !== location.pathname) navigate(target);
  }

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
            selectedKeys={[activeGroup]}
            onClick={({ key }) => onSelectGroup(String(key))}
            style={{ padding: 12 }}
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
            {subnavItems.length > 1 && (
              <nav
                className="gpt-subnav"
                aria-label={`${activeGroupNode?.title ?? "当前分组"}二级菜单`}
              >
                {subnavItems.map((item) => {
                  const active = item.path === activeChildPath;
                  return (
                    <Link
                      key={item.path}
                      to={item.path}
                      className={
                        active ? "gpt-subnav-item active" : "gpt-subnav-item"
                      }
                      aria-current={active ? "page" : undefined}
                    >
                      {item.title}
                    </Link>
                  );
                })}
              </nav>
            )}
            <NodeBanner pathname={location.pathname} />
            {/* nodeKey 变化即整页重挂载，保证切换节点后所有数据页面重新拉取 */}
            <Outlet key={nodeKey} />
            {settings.showFooter && (
              <Footer className="gpt-footer">
                GoPanel 管理面板 © {new Date().getFullYear()}
              </Footer>
            )}
          </Content>
        </Layout>
      </Layout>
      <SettingDrawer />
      <AiAssistant />
    </Layout>
  );
}
