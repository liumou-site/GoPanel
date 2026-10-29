/** 已安装应用面板：搜索 + 卡片网格（图标 / 运行状态 / 版本端口 / 电源操作） */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Button, Empty, Input, Pagination, Space, Spin, message } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import {
  getStoreInstalled,
  getStoreInstalledDetail,
  powerStoreInstalled,
} from "@/api/store";
import { getAccessSettings } from "@/api/access_settings";
import { useNode } from "@/context/NodeContext";
import type {
  StoreInstalledDetail,
  StoreInstalledItem,
} from "@/types/store/response";
import InstalledCard, { type StorePowerAction } from "./InstalledCard";
import InstalledDetailModal from "./InstalledDetailModal";
import InstalledInfoModal from "./InstalledInfoModal";
import InstalledLogsModal from "./InstalledLogsModal";
import InstalledParamsModal from "./InstalledParamsModal";
import UninstallModal from "./UninstallModal";

export default function InstalledPanel({
  refreshKey,
  onChanged,
}: {
  refreshKey: number;
  onChanged: () => void;
}) {
  const [rows, setRows] = useState<StoreInstalledItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(12);
  const [total, setTotal] = useState(0);
  const [keyword, setKeyword] = useState("");
  const [acting, setActing] = useState<Record<number, string>>({});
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

  const load = useCallback(
    async (p = page, ps = pageSize, kw = keyword) => {
      setLoading(true);
      try {
        const res = await getStoreInstalled({
          page: p,
          size: ps,
          keyword: kw || undefined,
        });
        setRows(res.list || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载已安装应用失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, keyword],
  );

  useEffect(() => {
    load(1, pageSize, "");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [refreshKey]);

  /** 卸载确认：打开主题化卸载对话框（动作预览 + 关联资源级联勾选清理） */
  const [uninstallItem, setUninstallItem] = useState<StoreInstalledItem | null>(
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
      load();
    } catch (err) {
      message.error(reportError(err, `${label}失败`));
      load();
    } finally {
      setActing((prev) => {
        const next = { ...prev };
        delete next[record.id];
        return next;
      });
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

  /** 应用信息弹窗（点击卡片应用名称，展示应用元数据） */
  const [infoItem, setInfoItem] = useState<StoreInstalledItem | null>(null);

  /** 安装参数弹窗（卡片「参数」按钮，展示安装时写入的变量） */
  const [paramsItem, setParamsItem] = useState<StoreInstalledItem | null>(null);

  return (
    <>
      <div className="store-toolbar">
        <Input.Search
          allowClear
          placeholder="搜索应用名称 / 标识"
          style={{ width: 240 }}
          onSearch={(value) => {
            setKeyword(value);
            load(1, pageSize, value);
          }}
        />
        <Button icon={<ReloadOutlined />} onClick={() => load()}>
          刷新
        </Button>
      </div>
      <Spin spinning={loading}>
        {rows.length === 0 ? (
          <Empty
            description={
              keyword
                ? "没有匹配的已安装应用"
                : "暂无已安装应用，可在「应用市场」安装"
            }
          />
        ) : (
          <div className="store-installed-grid">
            {rows.map((item) => (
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
          current={page}
          pageSize={pageSize}
          total={total}
          showSizeChanger
          onChange={(p, ps) => {
            setPage(p);
            setPageSize(ps);
            load(p, ps);
          }}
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
      <InstalledLogsModal item={logsItem} onClose={() => setLogsItem(null)} />
      <UninstallModal
        open={!!uninstallItem}
        record={uninstallItem}
        onClose={() => setUninstallItem(null)}
        onSuccess={() => {
          load();
          onChanged();
        }}
      />
    </>
  );
}
