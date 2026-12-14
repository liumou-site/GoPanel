/** 引擎能力详情：版本 / API / 存储驱动 / rootless / cgroup 与功能矩阵 */
import { Alert, Descriptions, Empty, Modal, Tag, Tooltip } from "antd";
import type { ContainerEngineCapabilities } from "@/types/container/capabilities";

const FEATURE_LABELS: Record<string, string> = {
  "container.update": "在线调整规格",
  "container.pause": "暂停 / 继续",
  "container.kill": "强制终止",
  "container.health": "健康检查",
  "container.events": "引擎事件",
  "container.files": "容器文件",
  "container.snapshot": "快照 / 回滚",
  "container.disk": "附加磁盘",
  "container.startup": "开机自启",
  "container.bind": "目录绑定",
  "container.archive": "模板 / 克隆 / 导出",
  "image.build": "镜像构建",
  "image.scan": "漏洞扫描",
  "image.import_export": "镜像导入 / 导出",
  "image.sync": "镜像同步",
  compose: "Compose 编排",
  "network.crud": "网络管理",
  "volume.crud": "卷管理",
  "daemon.config": "守护进程配置",
  "daemon.restart": "守护进程重启",
  "mirror.config": "镜像加速配置",
};

interface Props {
  open: boolean;
  caps: ContainerEngineCapabilities | null;
  loading?: boolean;
  onClose: () => void;
}

export default function EngineCapabilitiesModal({
  open,
  caps,
  loading,
  onClose,
}: Props) {
  const entries = Object.entries(FEATURE_LABELS);
  return (
    <Modal
      title={`引擎能力：${caps?.label ?? ""}`}
      open={open}
      onCancel={onClose}
      footer={null}
      width={720}
      loading={loading}
    >
      {!caps ? (
        <Empty description="暂无引擎能力数据" />
      ) : (
        <>
          {!caps.reachable && (
            <Alert
              type="error"
              showIcon
              style={{ marginBottom: 16 }}
              message="引擎当前不可达"
              description={caps.message || "请检查引擎状态与连接配置"}
            />
          )}
          {caps.warnings?.map((item) => (
            <Alert
              key={item}
              type="warning"
              showIcon
              style={{ marginBottom: 8 }}
              message={item}
            />
          ))}
          <Descriptions column={2} size="small" bordered>
            <Descriptions.Item label="引擎类型">{caps.kind}</Descriptions.Item>
            <Descriptions.Item label="版本">
              {caps.version || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="API 版本">
              {caps.api_version || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="存储驱动">
              {caps.storage_driver || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="Rootless">
              <Tag color={caps.rootless ? "green" : "default"}>
                {caps.rootless ? "是" : "否"}
              </Tag>
            </Descriptions.Item>
            <Descriptions.Item label="Cgroup 版本">
              {caps.cgroup_version || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="端点" span={2}>
              {caps.endpoint}
            </Descriptions.Item>
            {caps.security_options?.length ? (
              <Descriptions.Item label="安全选项" span={2}>
                {caps.security_options.map((item) => (
                  <Tag key={item} style={{ marginInlineEnd: 6 }}>
                    {item}
                  </Tag>
                ))}
              </Descriptions.Item>
            ) : null}
          </Descriptions>
          <div style={{ marginTop: 18, marginBottom: 8, fontWeight: 600 }}>
            功能矩阵
          </div>
          <div className="engine-capability-grid">
            {entries.map(([key, label]) => {
              const feature = caps.features[key];
              if (!feature) return null;
              return (
                <Tooltip key={key} title={feature.reason || label}>
                  <div className="engine-capability-item">
                    <span>{label}</span>
                    <Tag color={feature.enabled ? "green" : "default"}>
                      {feature.enabled ? "可用" : "不可用"}
                    </Tag>
                  </div>
                </Tooltip>
              );
            })}
          </div>
          {entries.some(([key]) => caps.features[key]?.reason) && (
            <div className="engine-capability-reasons">
              {entries
                .filter(([key]) => caps.features[key]?.reason)
                .map(([key, label]) => (
                  <div key={key}>
                    <Tag>{label}</Tag>
                    {caps.features[key]?.reason}
                  </div>
                ))}
            </div>
          )}
        </>
      )}
    </Modal>
  );
}
