/**
 * Docker 配置 Tab 的「常用配置」区块（镜像加速 / cgroup / 日志 / 网络开关）。
 *
 * 与 ConfigIPv6Fields、ConfigRuntimeFields 的分工按「改错代价」切：这里都是
 * 日常会调、调错也不至于让 Docker 起不来的项，因此平铺在表单里；真正危险的
 * 那批（存储驱动 / 地址池 / ulimit）收在 ConfigRuntimeFields 里默认收起。
 *
 * 列宽一律取 configGrid.ts 的契约常量，不在字段上写 span 魔法数：宽屏三列、
 * 中屏两列、窄屏单列；镜像加速这种多行输入独占整行。
 */
import {
  Col,
  Form,
  Input,
  InputNumber,
  Row,
  Select,
  Space,
  Switch,
  Tag,
  Tooltip,
} from "antd";
import type { DockerDaemonStatus } from "@/types/container/response";
import DaemonStatusTag from "./DaemonStatusTag";
import { FIELD_COL, FULL_COL, HALF_COL, ROW_GUTTER } from "./configGrid";
import { mirrorsRule } from "./daemonConfigForm";
import { itemTip } from "./daemonItemMeta";

export default function ConfigCommonFields({
  status,
}: {
  /** 守护进程实际生效状态（用于展示配置值与实际值的对照） */
  status?: DockerDaemonStatus | null;
}) {
  const itemOf = (key: string) => status?.items?.find((it) => it.key === key);

  return (
    <>
      <Row gutter={ROW_GUTTER}>
        <Col {...FULL_COL}>
          <Form.Item
            label="镜像加速"
            name="registry-mirrors"
            tooltip={itemTip("registry-mirrors")}
            rules={[{ validator: mirrorsRule }]}
          >
            <Input.TextArea
              rows={4}
              placeholder={"https://docker.1ms.run\nhttps://docker.1panel.live"}
            />
          </Form.Item>
        </Col>
      </Row>

      <Row gutter={ROW_GUTTER}>
        <Col {...FIELD_COL}>
          <Form.Item
            label={
              <Space>
                Cgroup Driver
                <DaemonStatusTag item={itemOf("cgroup-driver")} />
              </Space>
            }
            name="cgroup-driver"
            tooltip={itemTip("cgroup-driver")}
          >
            <Select
              options={[
                { value: "systemd", label: "systemd" },
                { value: "cgroupfs", label: "cgroupfs" },
              ]}
            />
          </Form.Item>
        </Col>
        <Col {...FIELD_COL}>
          <Form.Item
            label="日志单文件大小"
            name="log-max-size"
            tooltip={itemTip("log-max-size")}
          >
            <Input placeholder="10m" />
          </Form.Item>
        </Col>
        <Col {...FIELD_COL}>
          <Form.Item
            label="日志保留份数"
            name="log-max-file"
            tooltip={itemTip("log-max-file")}
          >
            <InputNumber min={1} max={100} style={{ width: "100%" }} />
          </Form.Item>
        </Col>
      </Row>

      <Row gutter={ROW_GUTTER}>
        <Col {...HALF_COL}>
          <Form.Item
            label={
              <Space>
                iptables
                <Tag>自动配置防火墙规则</Tag>
                {status?.firewall_backend ? (
                  <Tooltip
                    title={`引擎当前使用的防火墙后端：${status.firewall_backend}`}
                  >
                    <Tag color="blue">{status.firewall_backend}</Tag>
                  </Tooltip>
                ) : null}
              </Space>
            }
            name="iptables"
            valuePropName="checked"
            tooltip={itemTip("iptables")}
          >
            <Switch />
          </Form.Item>
        </Col>
        <Col {...HALF_COL}>
          <Form.Item
            label={
              <Space>
                Live Restore
                <DaemonStatusTag item={itemOf("live-restore")} />
              </Space>
            }
            name="live-restore"
            valuePropName="checked"
            tooltip={itemTip("live-restore")}
          >
            <Switch />
          </Form.Item>
        </Col>
      </Row>
    </>
  );
}
