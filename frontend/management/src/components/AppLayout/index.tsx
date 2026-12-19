/** 主布局 — 液态玻璃：背景光斑 + 悬浮玻璃头部 + 玻璃侧栏 + 玻璃内容区 */
import { useEffect, useMemo, useState } from "react";
import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { Breadcrumb, Layout, Menu } from "antd";
import { useAuth } from "@/context/AuthContext";
import { useNode } from "@/context/NodeContext";
import { useTheme } from "@/context/ThemeContext";
import { menuTree, type MenuNode } from "@/router/menu";
import { getBastionStatus } from "@/api/bastion";
import HeaderBar from "./HeaderBar";
import BackgroundLayer from "@/components/BackgroundLayer";
import SettingDrawer from "./SettingDrawer";
import AiAssistant from "@/components/AiAssistant";
import { NodeBanner } from "@/components/NodeSwitcher";
import { useSelectDropdownFix } from "@/hooks/useSelectDropdownFix";

import { resolveActiveGroup, resolveCrumbs, toAntdItems } from "./nav";

const { Header, Sider, Content, Footer } = Layout;

/** 堡垒机功能关闭时隐藏菜单入口（关闭状态由配置文件 [bastion] enabled 控制） */
function filterMenuTree(
  nodes: MenuNode[],
  bastionEnabled: boolean,
): MenuNode[] {
  if (bastionEnabled) return nodes;
  return nodes
    .map((node) => {
      if (!node.children) return node;
      const children = node.children.filter(
        (child) => child.path !== "/manager/bastion",
      );
      return { ...node, children };
    })
    .filter((node) => !node.children || node.children.length > 0);
}

export default function AppLayout() {
  const navigate = useNavigate();
  const location = useLocation();
  const { settings } = useTheme();
  const { logout } = useAuth();
  const { current } = useNode();
  const [collapsed, setCollapsed] = useState(false);
  const [bastionEnabled, setBastionEnabled] = useState(true);
  useSelectDropdownFix();

  useEffect(() => {
    let cancelled = false;
    getBastionStatus()
      .then((res) => {
        if (!cancelled) setBastionEnabled(res.enabled !== false);
      })
      .catch(() => {
        // 状态接口异常时保持入口可见，由堡垒机页面自身展示错误，不做静默隐藏
      });
    return () => {
      cancelled = true;
    };
  }, []);

  // 切换受管节点后强制重挂载当前页面：
  // 资源域请求的 URL 前缀由拦截器按「当前节点」实时改写，但页面里的数据是
  // 挂载时拉的——不重挂载就会继续摆着上一个节点的列表（切了节点却像没生效）。
  // 用 key 重挂整棵路由子树是最省事且不漏页面的做法：所有页面的 hook、
  // 分页、筛选、WebSocket 都会按新节点重新初始化。
  const nodeKey = current?.uuid ?? "local";

  const activeGroup = useMemo(
    () => resolveActiveGroup(location.pathname),
    [location.pathname],
  );
  const [openKeys, setOpenKeys] = useState<string[]>([activeGroup]);
  const menuItems = useMemo(
    () => toAntdItems(filterMenuTree(menuTree, bastionEnabled)),
    [bastionEnabled],
  );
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
            className="gpt-sider-menu"
            mode="inline"
            items={menuItems}
            selectedKeys={[location.pathname]}
            openKeys={openKeys}
            onOpenChange={(keys) => setOpenKeys(keys as string[])}
            onClick={({ key }) => navigate(key)}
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
