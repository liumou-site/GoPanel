/** 站点配置落盘弹窗：选择目标 Web 服务（宿主机 / 容器），写入配置并重载 */
import { reportError } from "@/utils/error";
import { useEffect, useState } from "react";
import {
  Alert,
  Badge,
  Button,
  Modal,
  Radio,
  Space,
  Spin,
  Tag,
  Typography,
  message,
} from "antd";
import { CloudUploadOutlined } from "@ant-design/icons";
import {
  applyAllProxySites,
  applyProxySite,
  getProxyTargets,
} from "@/api/proxy";
import type {
  ProxyApplyAllResult,
  ProxyApplyResult,
  ProxyItem,
  WebServerTarget,
} from "@/types/manager/network/response";

const MODE_LABEL: Record<string, string> = {
  native: "宿主机",
  docker: "容器",
};

export default function ProxyDeployModal({
  open,
  record,
  onClose,
  onApplied,
}: {
  open: boolean;
  /** 目标站点（空=全量落盘） */
  record: ProxyItem | null;
  onClose: () => void;
  /** 落盘成功后回调（父页面刷新列表） */
  onApplied?: () => void;
}) {
  const [targets, setTargets] = useState<WebServerTarget[]>([]);
  const [loading, setLoading] = useState(false);
  const [selected, setSelected] = useState<string>("");
  const [applying, setApplying] = useState(false);
  const [result, setResult] = useState<
    ProxyApplyResult | ProxyApplyAllResult | null
  >(null);

  useEffect(() => {
    if (!open) {
      setResult(null);
      return;
    }
    setLoading(true);
    getProxyTargets()
      .then((list) => {
        const usable = list.filter((t) => t.installed);
        setTargets(usable);
        const def = usable.find((t) => t.running && t.writable) ?? usable[0];
        setSelected(def ? def.key : "");
      })
      .catch((err) => message.error(reportError(err, "加载落盘目标失败")))
      .finally(() => setLoading(false));
  }, [open]);

  const apply = async () => {
    if (!selected) return;
    setApplying(true);
    try {
      if (record) {
        const res = await applyProxySite(record.id, selected);
        setResult(res);
        message.success(
          `站点配置已写入 ${res.conf_file}${res.reloaded ? "，服务已重载" : ""}`,
        );
      } else {
        const res = await applyAllProxySites(selected);
        setResult(res);
        message.success(
          `全量落盘完成：写出 ${res.applied} 个，未变更 ${res.unchanged} 个，失败 ${res.failed} 个`,
        );
      }
      onApplied?.();
    } catch (err) {
      message.error(reportError(err, "落盘失败"));
    } finally {
      setApplying(false);
    }
  };

  const targetLabel = (t: WebServerTarget) => (
    <Space size={6} wrap>
      <b>{t.display_name}</b>
      <Tag color={t.run_mode === "docker" ? "blue" : "purple"}>
        {MODE_LABEL[t.run_mode] ?? t.run_mode}
      </Tag>
      {t.container && <Tag>{t.container}</Tag>}
      {t.running ? (
        <Badge status="success" text="运行中" />
      ) : (
        <Badge status="warning" text="已停止" />
      )}
      {!t.writable && <Tag color="red">目录不可写</Tag>}
      {t.version && <Tag>v{t.version}</Tag>}
    </Space>
  );

  return (
    <Modal
      title={record ? `落盘部署站点「${record.name}」` : "全量落盘站点配置"}
      open={open}
      onCancel={onClose}
      width={680}
      footer={
        <Space>
          <Button onClick={onClose}>关闭</Button>
          <Button
            type="primary"
            icon={<CloudUploadOutlined />}
            disabled={!selected}
            loading={applying}
            onClick={apply}
          >
            写入并重载
          </Button>
        </Space>
      }
    >
      <Spin spinning={loading}>
        {targets.length === 0 && !loading && (
          <Alert
            type="warning"
            showIcon
            message="未检测到可用的 Web 服务"
            description="可先通过「服务管理」确认宿主机 nginx/openresty/caddy 安装情况，或在应用商店安装 OpenResty 容器。"
          />
        )}
        {targets.length > 0 && (
          <>
            <Typography.Paragraph type="secondary" style={{ marginTop: 8 }}>
              选择站点配置的写入目标。面板会渲染站点配置写入其配置目录，执行语法检查
              （失败自动回滚），通过后重载服务使其生效。
            </Typography.Paragraph>
            <Radio.Group
              value={selected}
              onChange={(e) => setSelected(e.target.value)}
              style={{ display: "flex", flexDirection: "column", gap: 8 }}
            >
              {targets.map((t) => (
                <Radio key={t.key} value={t.key}>
                  <Space size={8} wrap>
                    {targetLabel(t)}
                    <Typography.Text type="secondary" code>
                      {t.conf_dir}
                    </Typography.Text>
                  </Space>
                  {t.warning && (
                    <Alert
                      type="warning"
                      showIcon
                      style={{ marginTop: 4, marginLeft: 24 }}
                      message={t.warning}
                    />
                  )}
                </Radio>
              ))}
            </Radio.Group>
          </>
        )}
        {result && "errors" in result && result.errors?.length > 0 && (
          <Alert
            type="error"
            showIcon
            style={{ marginTop: 12 }}
            message="部分站点落盘失败"
            description={
              <ul style={{ margin: 0, paddingLeft: 18 }}>
                {result.errors.map((e, i) => (
                  <li key={i}>{e}</li>
                ))}
              </ul>
            }
          />
        )}
      </Spin>
    </Modal>
  );
}
