/**
 * 应用商店页
 *
 * 三个标签页：
 *  - 应用市场：聚合所有仓库源的应用，卡片式浏览，点击即可安装
 *  - 仓库源：填写任意仓库地址即可接入商店内容（本地目录 / 远端地址）
 *  - 已安装：查看、卸载与清理已安装应用
 */
import { useState } from "react";
import { Tabs } from "antd";
import PageTitle from "@/components/PageTitle";
import type { StoreAppItem } from "@/types/store/response";
import { useStore } from "@/hooks/useStore";
import InstallDrawer from "./InstallDrawer";
import InstalledPanel from "./InstalledPanel";
import RepoPanel from "./RepoPanel";
import StoreMarket from "./StoreMarket";
import StoreOverviewStats from "./StoreOverview";
import "./store.css";

export default function ManagerStore() {
  const store = useStore();
  const [drawerApp, setDrawerApp] = useState<StoreAppItem | null>(null);

  return (
    <div>
      <PageTitle title="应用商店" />
      <StoreOverviewStats overview={store.overview} />
      <Tabs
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
                onSync={store.sync}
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
                  )
                }
                onOpenApp={setDrawerApp}
              />
            ),
          },
          {
            key: "repos",
            label: "仓库源",
            children: <RepoPanel onChanged={store.refreshAll} />,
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
        ]}
      />
      <InstallDrawer
        app={drawerApp}
        open={!!drawerApp}
        onClose={() => setDrawerApp(null)}
        onInstalled={store.refreshAll}
      />
    </div>
  );
}
