/** 已安装应用面板：筛选栏 + 卡片网格（图标 / 运行状态 / 版本端口 / 电源操作） + 分页 */
import { reportError, taskFailureMessage } from "@/utils/error";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Button, Empty, Modal, Pagination, Space, Spin, message } from "antd";
import TaskProgress from "@/components/TaskProgress";
import {
  checkStoreInstalledUpdates,
  getStoreInstalledDetail,
  powerStoreInstalled,
} from "@/api/storeInstalled";
import { getAccessSettings } from "@/api/access_settings";
import { useNode } from "@/context/NodeContext";
import type {
  StoreInstalledDetail,
  StoreInstalledItem,
} from "@/types/store/response";
import { useInstalledApps } from "@/hooks/useInstalledApps";
import InstalledCard, { type StorePowerAction } from "./InstalledCard";
import InstalledDetailModal from "./InstalledDetailModal";
import InstalledExportModal from "./InstalledExportModal";
import InstalledInfoModal from "./InstalledInfoModal";
import InstalledLogsModal from "./InstalledLogsModal";
import InstalledParamsModal from "./InstalledParamsModal";
import InstalledToolbar from "./InstalledToolbar";
import UninstallModal from "./UninstallModal";
import UpgradeModal from "./UpgradeModal";

export default function InstalledPanel({
  refreshKey,
  onChanged,
}: {
  refreshKey: number;
  onChanged: () => void;
}) {
  const list = useInstalledApps(refreshKey);
  const [acting, setActing] = useState<Record<number, string>>({});
  /** 更新检测后台任务 ID：任务期间打开进度弹窗，关闭后任务仍在后台执行 */
  const [checkTaskId, setCheckTaskId] = useState("");
  /** 安装中应用的后台任务 ID：点击卡片「安装中」打开进度弹窗看实时输出 */
  const [installTaskId, setInstallTaskId] = useState("");
  const [detail, setDetail] = useState<StoreInstalledDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [logsItem, setLogsItem] = useState<StoreInstalledItem | null>(null);
  /** 系统设置中的访问地址：端口点击跳转的 URL 拼接基础（未配置时回退当前主机） */
  const [accessAddress, setAccessAddress] = useState("");

  // 进入页面时读取访问地址设置（失败不影响列表，仅打印日志，端口回退当前主机）
  useEffect(() => {
    getAccessSettings()
      .then((data) => setAccessAddress(data.address))
      .catch((err) => console.error("读取访问地址配置失败", err));
  }, []);

  // 选中受管节点时，应用跑在节点上：访问地址取节点自身地址（本机配置对它无效）
  const { current, nodes, isAll } = useNode();
  const remoteHost = useMemo(() => {
    if (isAll || !current) return "";
    const address = nodes.find((n) => n.uuid === current.uuid)?.address || "";
    if (!address) return "";
    try {
      return new URL(address).hostname;
    } catch {
      return "";
    }
  }, [current, isAll, nodes]);
  const visitAddress = remoteHost || accessAddress;

  /** 卸载确认：打开主题化卸载对话框（动作预览 + 关联资源级联勾选清理） */
  const [uninstallItem, setUninstallItem] = useState<StoreInstalledItem | null>(
    null,
  );

  /** 应用信息弹窗（点击卡片应用名称，展示应用元数据） */
  const [infoItem, setInfoItem] = useState<StoreInstalledItem | null>(null);

  /** 安装参数弹窗（卡片「参数」按钮，展示安装时写入的变量） */
  const [paramsItem, setParamsItem] = useState<StoreInstalledItem | null>(null);

  /** 导出弹窗（卡片「导出」按钮，导出离线安装包） */
  const [exportItem, setExportItem] = useState<StoreInstalledItem | null>(null);

  /** 一键更新弹窗（可升级时卡片上的「一键更新」按钮） */
  const [upgradeItem, setUpgradeItem] = useState<StoreInstalledItem | null>(
    null,
  );

  /** 电源操作：启动（up -d）/ 停止 / 重启（行内 loading，完成后刷新运行状态） */
  const handlePower = async (
    record: StoreInstalledItem,
    action: StorePowerAction,
  ) => {
    const label =
      action === "start" ? "启动" : action === "stop" ? "停止" : "重启";
    setActing((prev) => ({ ...prev, [record.id]: action }));
    try {
      await powerStoreInstalled(record.id, action);
      message.success(`${label}指令执行完成`);
    } catch (err) {
      message.error(reportError(err, `${label}失败`));
    } finally {
      setActing((prev) => {
        const next = { ...prev };
        delete next[record.id];
        return next;
      });
      list.refresh();
    }
  };

  /** 主动检测已安装应用更新：创建后台任务并打开进度弹窗，完成后刷新列表 */
  const handleCheckUpdates = async () => {
    try {
      const { task_id } = await checkStoreInstalledUpdates();
      setCheckTaskId(task_id);
    } catch (err) {
      message.error(reportError(err, "检查更新失败"));
    }
  };

  /** 查看安装记录详情（含渲染后的编排文件） */
  const handleDetail = async (record: StoreInstalledItem) => {
    setDetailLoading(true);
    try {
      setDetail(await getStoreInstalledDetail(record.id));
    } catch (err) {
      message.error(reportError(err, "读取详情失败"));
    } finally {
      setDetailLoading(false);
    }
  };

  /** 空态：有筛选条件时给出「筛选无命中 + 一键清空」，否则引导去应用市场安装 */
  const renderEmpty = useCallback(() => {
    if (!list.filtered) {
      return <Empty description="暂无已安装应用，可在「应用市场」安装" />;
    }
    return (
      <Empty description="当前筛选条件下没有匹配的已安装应用">
        <Button size="small" onClick={list.resetFilters}>
          清空筛选
        </Button>
      </Empty>
    );
  }, [list.filtered, list.resetFilters]);

  return (
    <>
      <InstalledToolbar
        filters={list.filters}
        categories={list.categories}
        authors={list.authors}
        filtered={list.filtered}
        onFilterChange={list.applyFilters}
        onReset={list.resetFilters}
        onRefresh={list.refresh}
        onCheckUpdates={handleCheckUpdates}
        checkingUpdates={!!checkTaskId}
      />
      <Spin spinning={list.loading}>
        {list.rows.length === 0 ? (
          renderEmpty()
        ) : (
          <div className="store-installed-grid">
            {list.rows.map((item) => (
              <InstalledCard
                key={item.id}
                item={item}
                accessAddress={visitAddress}
                acting={acting[item.id] || ""}
                onPower={handlePower}
                onUninstall={setUninstallItem}
                onDetail={handleDetail}
                onLogs={setLogsItem}
                onInfo={setInfoItem}
                onParams={setParamsItem}
                onExport={setExportItem}
                onUpgrade={setUpgradeItem}
                onInstallProgress={(record) => {
                  if (!record.install_task_id) {
                    message.warning("未找到进行中的安装任务，请刷新列表后重试");
                    return;
                  }
                  setInstallTaskId(record.install_task_id);
                }}
              />
            ))}
          </div>
        )}
      </Spin>
      <Space
        style={{ marginTop: 12, justifyContent: "flex-end", width: "100%" }}
      >
        <Pagination
          size="small"
          current={list.page}
          pageSize={list.pageSize}
          total={list.total}
          showSizeChanger
          showTotal={(t) => `共 ${t} 个应用`}
          pageSizeOptions={[12, 24, 48, 96]}
          onChange={list.changePage}
        />
      </Space>
      <InstalledDetailModal
        detail={detail}
        loading={detailLoading}
        onClose={() => setDetail(null)}
      />
      <InstalledInfoModal item={infoItem} onClose={() => setInfoItem(null)} />
      <InstalledParamsModal
        item={paramsItem}
        onClose={() => setParamsItem(null)}
      />
      <InstalledExportModal
        record={exportItem}
        onClose={() => setExportItem(null)}
      />
      <InstalledLogsModal item={logsItem} onClose={() => setLogsItem(null)} />
      <UninstallModal
        open={!!uninstallItem}
        record={uninstallItem}
        onClose={() => setUninstallItem(null)}
        onSuccess={() => {
          list.refresh();
          onChanged();
        }}
      />
      <UpgradeModal
        open={!!upgradeItem}
        record={upgradeItem}
        onClose={() => setUpgradeItem(null)}
        onSuccess={() => {
          list.refresh();
          onChanged();
        }}
      />
      <Modal
        open={!!checkTaskId}
        title="检测已安装应用更新"
        footer={null}
        width={640}
        onCancel={() => setCheckTaskId("")}
        destroyOnHidden
      >
        <TaskProgress
          key={checkTaskId}
          taskId={checkTaskId}
          subject="检测更新"
          runningHint="正在后台检测已安装应用的实际版本与镜像更新，可关闭本窗口稍后在「任务中心」查看"
          onSuccess={(task) => {
            list.refresh();
            message.success(task.result || "更新检测完成");
          }}
          onFail={(task) => message.error(taskFailureMessage(task))}
        />
      </Modal>
      <Modal
        open={!!installTaskId}
        title="安装任务进度"
        footer={null}
        width={720}
        onCancel={() => {
          setInstallTaskId("");
          list.refresh();
          onChanged();
        }}
        destroyOnHidden
      >
        {installTaskId ? (
          <TaskProgress
            key={installTaskId}
            taskId={installTaskId}
            subject="安装"
            runningHint="正在后台安装，可关闭本窗口稍后在「任务中心」查看实时进度或强制终止"
            onSuccess={(task) => {
              list.refresh();
              onChanged();
              message.success(task.result || "安装完成");
            }}
            onFail={(task) => {
              list.refresh();
              onChanged();
              message.error(taskFailureMessage(task));
            }}
          />
        ) : null}
      </Modal>
    </>
  );
}
