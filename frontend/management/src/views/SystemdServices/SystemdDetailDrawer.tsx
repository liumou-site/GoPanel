/** systemd 服务详情抽屉：unit 属性、systemctl status 与 journalctl 最近日志 */

import {
  Descriptions,
  Drawer,
  Empty,
  Flex,
  Spin,
  Tabs,
  Tag,
  Typography,
} from "antd";
import type { SystemdDetail } from "@/types/systemd/response";
import { SystemdStateTag, systemdEnabledMeta } from "./SystemdStateTag";

interface Props {
  open: boolean;
  detail: SystemdDetail | null;
  loading: boolean;
  onClose: () => void;
}

/** 状态输出 / 日志统一用等宽预格式展示 */
function OutputBlock({ value, empty }: { value: string; empty: string }) {
  if (!value.trim())
    return <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={empty} />;
  return <pre className="sd-output">{value}</pre>;
}

export default function SystemdDetailDrawer({
  open,
  detail,
  loading,
  onClose,
}: Props) {
  const unit = detail?.unit;
  const enabled = unit ? systemdEnabledMeta(unit) : null;

  return (
    <Drawer
      open={open}
      size={760}
      onClose={onClose}
      title={
        unit ? (
          <Flex align="center" gap={8} wrap>
            <span className="sd-drawer-title">{unit.name}</span>
            <SystemdStateTag unit={unit} />
            {enabled && <Tag color={enabled.color}>{enabled.label}</Tag>}
          </Flex>
        ) : (
          "systemd 服务详情"
        )
      }
    >
      {loading ? (
        <Flex justify="center" style={{ padding: 64 }}>
          <Spin />
        </Flex>
      ) : detail && unit ? (
        <Tabs
          defaultActiveKey="overview"
          items={[
            {
              key: "overview",
              label: "概览",
              children: (
                <Descriptions column={2} size="small" bordered>
                  <Descriptions.Item label="描述" span={2}>
                    {unit.description || "-"}
                  </Descriptions.Item>
                  <Descriptions.Item label="Load 状态">
                    {unit.load_state || "-"}
                  </Descriptions.Item>
                  <Descriptions.Item label="运行状态">
                    {unit.active_state || "-"} / {unit.sub_state || "-"}
                  </Descriptions.Item>
                  <Descriptions.Item label="Unit 文件状态">
                    {unit.unit_file_state || "-"}
                  </Descriptions.Item>
                  <Descriptions.Item label="服务类型">
                    {detail.service_type || "-"}
                  </Descriptions.Item>
                  <Descriptions.Item label="主进程 PID">
                    {detail.main_pid || "-"}
                  </Descriptions.Item>
                  <Descriptions.Item label="退出码">
                    {detail.result || "-"} / {detail.exec_main_status}
                  </Descriptions.Item>
                  <Descriptions.Item label="状态时间">
                    {detail.active_since || "-"}
                  </Descriptions.Item>
                  <Descriptions.Item label="Unit 文件">
                    {detail.fragment_path ? (
                      <Typography.Text copyable className="sd-path">
                        {detail.fragment_path}
                      </Typography.Text>
                    ) : (
                      "-"
                    )}
                  </Descriptions.Item>
                  <Descriptions.Item label="Drop-in">
                    <span className="sd-path">
                      {detail.drop_in_paths || "-"}
                    </span>
                  </Descriptions.Item>
                  <Descriptions.Item label="启动命令" span={2}>
                    <span className="sd-exec">{detail.exec_start || "-"}</span>
                  </Descriptions.Item>
                </Descriptions>
              ),
            },
            {
              key: "status",
              label: "状态输出",
              children: (
                <OutputBlock
                  value={detail.status_text}
                  empty="systemctl status 没有输出"
                />
              ),
            },
            {
              key: "logs",
              label: "最近日志",
              children: (
                <OutputBlock
                  value={detail.logs}
                  empty="journalctl 没有可用日志"
                />
              ),
            },
          ]}
        />
      ) : (
        <Empty description="暂无服务详情" />
      )}
    </Drawer>
  );
}
