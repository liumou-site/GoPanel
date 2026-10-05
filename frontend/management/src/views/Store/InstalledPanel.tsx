/** 已安装应用面板：搜索 + 卡片网格（图标 / 运行状态 / 版本端口 / 电源操作） */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Empty, Input, Pagination, Space, Spin, message } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import {
  deleteStoreInstalled,
  getStoreInstalled,
  getStoreInstalledDetail,
  powerStoreInstalled,
} from "@/api/store";
import { getAccessSettings } from "@/api/access_settings";
import type {
  StoreInstalledDetail,
  StoreInstalledItem,
} from "@/types/store/response";
import InstalledCard, { type StorePowerAction } from "./InstalledCard";
import InstalledDetailModal from "./InstalledDetailModal";
import InstalledLogsModal from "./InstalledLogsModal";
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

  /** 删除安装记录（不卸载容器，仅清理误装 / 残留记录） */
  const handleDelete = async (record: StoreInstalledItem) => {
    try {
      await deleteStoreInstalled(record.id);
      message.success("记录已删除");
      setDetail(null);
      load();
      onChanged();
    } catch (err) {
      message.error(reportError(err, "删除记录失败"));
    }
  };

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
                accessAddress={accessAddress}
                acting={acting[item.id] || ""}
                onPower={handlePower}
                onUninstall={setUninstallItem}
                onDetail={handleDetail}
                onLogs={setLogsItem}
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
        onDelete={handleDelete}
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
