/**
 * 应用商店页：应用市场 / 仓库源 / 已安装 / 离线安装 / 商店设置 / GitHub 加速。
 */
import { useEffect, useRef, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Tabs, Modal, message } from "antd";
import PageTitle from "@/components/PageTitle";
import TaskProgress from "@/components/TaskProgress";
import type { StoreAppItem } from "@/types/store/response";
import { useStore } from "@/hooks/useStore";
import InstallDrawer from "./InstallDrawer";
import InstalledPanel from "./InstalledPanel";
import GithubAccelPanel from "./GithubAccelPanel";
import OfflinePanel from "./OfflinePanel";
import RepoPanel from "./RepoPanel";
import StoreMarket from "./StoreMarket";
import StoreOverviewStats from "./StoreOverview";
import StoreSettingsPanel from "./StoreSettingsPanel";
import "./store.css";
import { taskFailureMessage } from "@/utils/error";

/** 标签页键（用于校验 URL 的 tab 参数，非法值回退应用市场） */
const STORE_TAB_KEYS = [
  "market",
  "repos",
  "installed",
  "offline",
  "settings",
  "github-accel",
];

export default function ManagerStore() {
  const store = useStore();
  const [drawerApp, setDrawerApp] = useState<StoreAppItem | null>(null);
  /** 仓库源列表刷新信号：同步任务完成后重载，最后更新时间无需手动刷新页面 */
  const [reposRefresh, setReposRefresh] = useState(0);
  // 首页「已安装应用」卡片用 ?tab=installed 直达已安装列表
  const [params, setParams] = useSearchParams();
  const rawTab = params.get("tab") || "market";
  const activeTab = STORE_TAB_KEYS.includes(rawTab) ? rawTab : "market";

  /** 切换标签页并同步到 URL（应用市场为默认值，不写参数） */
  const changeTab = (key: string) => {
    const next = new URLSearchParams(params);
    if (key === "market") {
      next.delete("tab");
    } else {
      next.set("tab", key);
    }
    setParams(next, { replace: true });
  };

  // ?ident=<标识> 深链：其它页面（如远程桌面缺 guacd 时）跳转过来，
  // 自动定位到该应用并打开安装抽屉；当前列表没有时按标识搜索一次
  const identParam = params.get("ident");
  const deepSearched = useRef(false);
  useEffect(() => {
    if (!identParam || store.loading) return;
    const app = store.rows.find((r) => r.ident === identParam);
    if (app) {
      setDrawerApp(app);
      const next = new URLSearchParams(params);
      next.delete("ident");
      setParams(next, { replace: true });
      return;
    }
    // 首屏（可能分页 / 架构过滤）没找到：用 ident 当关键字补搜一次
    if (!deepSearched.current) {
      deepSearched.current = true;
      store.setKeyword(identParam);
      void store.loadApps(identParam);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [identParam, store.loading, store.rows]);

  return (
    <div>
      <PageTitle title="应用商店" />
      <StoreOverviewStats overview={store.overview} />
      <Tabs
        activeKey={activeTab}
        onChange={changeTab}
        items={[
          {
            key: "market",
            label: "应用市场",
            children: (
              <StoreMarket
                overview={store.overview}
                rows={store.rows}
                loading={store.loading}
                syncing={store.syncing}
                keyword={store.keyword}
                category={store.category}
                appType={store.appType}
                channel={store.channel}
                author={store.author}
                archOnly={store.archOnly}
                hostArch={store.hostArch}
                upgradableOnly={store.upgradableOnly}
                sortBy={store.sortBy}
                page={store.page}
                pageSize={store.pageSize}
                total={store.total}
                onKeywordChange={store.setKeyword}
                onCategoryChange={(value) => {
                  store.setCategory(value);
                  store.loadApps(
                    store.keyword,
                    value,
                    store.appType,
                    store.channel,
                    store.archOnly,
                    undefined,
                    store.author,
                  );
                }}
                onTypeChange={(value) => {
                  store.setAppType(value);
                  store.loadApps(
                    store.keyword,
                    store.category,
                    value,
                    store.channel,
                    store.archOnly,
                    undefined,
                    store.author,
                  );
                }}
                onChannelChange={(value) => {
                  store.setChannel(value);
                  store.loadApps(
                    store.keyword,
                    store.category,
                    store.appType,
                    value,
                    store.archOnly,
                    undefined,
                    store.author,
                  );
                }}
                onAuthorChange={(value) => {
                  store.setAuthor(value);
                  store.loadApps(
                    store.keyword,
                    store.category,
                    store.appType,
                    store.channel,
                    store.archOnly,
                    undefined,
                    value,
                  );
                }}
                onArchOnlyChange={(value) => {
                  store.setArchOnly(value);
                  store.loadApps(
                    store.keyword,
                    store.category,
                    store.appType,
                    store.channel,
                    value,
                    undefined,
                    store.author,
                  );
                }}
                onUpgradableChange={(value) => {
                  store.setUpgradableOnly(value);
                  store.loadApps(
                    store.keyword,
                    store.category,
                    store.appType,
                    store.channel,
                    store.archOnly,
                    undefined,
                    store.author,
                    value,
                  );
                }}
                onSortChange={(value) => {
                  store.setSortBy(value);
                  store.loadApps(
                    store.keyword,
                    store.category,
                    store.appType,
                    store.channel,
                    store.archOnly,
                    undefined,
                    store.author,
                    store.upgradableOnly,
                    store.page,
                    store.pageSize,
                    value,
                  );
                }}
                onSearch={(keyword, category) =>
                  store.loadApps(
                    keyword,
                    category,
                    store.appType,
                    store.channel,
                    store.archOnly,
                    undefined,
                    store.author,
                  )
                }
                onSync={() => void store.sync()}
                onRefresh={store.refreshAll}
                onPageChange={(page, pageSize) =>
                  store.loadApps(
                    store.keyword,
                    store.category,
                    store.appType,
                    store.channel,
                    store.archOnly,
                    undefined,
                    store.author,
                    store.upgradableOnly,
                    page,
                    pageSize,
                    store.sortBy,
                  )
                }
                onOpenApp={setDrawerApp}
              />
            ),
          },
          {
            key: "repos",
            label: "仓库源",
            children: (
              <RepoPanel
                refreshKey={reposRefresh}
                onChanged={store.refreshAll}
                onSync={(id) => store.sync(id)}
              />
            ),
          },
          {
            key: "installed",
            label: "已安装",
            children: (
              <InstalledPanel
                refreshKey={store.installedRefresh}
                onChanged={store.loadOverview}
              />
            ),
          },
          {
            key: "offline",
            label: "离线安装",
            children: (
              <OfflinePanel
                onOpenApp={setDrawerApp}
                refreshKey={store.installedRefresh}
              />
            ),
          },
          {
            key: "settings",
            label: "商店设置",
            children: <StoreSettingsPanel />,
          },
          {
            key: "github-accel",
            label: "GitHub 加速",
            children: <GithubAccelPanel />,
          },
        ]}
      />
      <InstallDrawer
        app={drawerApp}
        open={!!drawerApp}
        onClose={() => setDrawerApp(null)}
        onInstalled={store.refreshAll}
      />
      <Modal
        open={!!store.syncTaskId}
        title="同步应用仓库"
        footer={null}
        width={640}
        onCancel={() => store.setSyncTaskId("")}
        destroyOnHidden
      >
        <TaskProgress
          key={store.syncTaskId}
          taskId={store.syncTaskId}
          subject="同步仓库"
          runningHint="正在后台拉取仓库源与应用清单，可关闭本窗口稍后在「任务中心」查看"
          onSuccess={(task) => {
            void store.refreshAll();
            // 仓库源表格的最后更新时间由同步任务回写，任务完成后需重载
            setReposRefresh((v) => v + 1);
            message.success(task.result || "仓库同步完成");
          }}
          onFail={(task) => message.error(taskFailureMessage(task))}
        />
      </Modal>
    </div>
  );
}
