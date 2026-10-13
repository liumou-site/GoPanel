/**
 * Docker 配置 Tab 的 IPv6 区块：daemon 的 IPv6 开关 + 三个附属字段。
 *
 * 单独成文件的理由有两个，都不是为了拆着好看：
 *   · 附属字段（enable-ipv6 / ip6tables / 地址池）只在 daemon 开启 IPv6 后
 *     才有意义，`ipv6` 这个 watch 值因此要跨字段共享 —— 放进同一个组件里，
 *     这个约束就是局部状态；散在外层表单里，每个用到的字段都得自己 watch 一次。
 *   · 地址池是 daemon.json 里少数「写错就整机容器全停」的字段，校验规则
 *     （合法 IPv6 网段 + 前缀位宽）跟着字段走，不与外层表单的其他规则混在一起。
 *
 * `ipv6` 关闭时附属字段统一置灰，并在保存时由外层显式清掉（后端也会丢弃）。
 */
import {
  Alert,
  Col,
  Divider,
  Form,
  Input,
  Row,
  Space,
  Switch,
  Tooltip,
} from "antd";
import type { DockerDaemonStatus } from "@/types/docker/response";
import { isIPv6 } from "@/utils/netLiteral";
import DaemonStatusTag from "./DaemonStatusTag";
import { itemVersionOf } from "./useDaemonVersion";

/** 地址池校验：留空放行，填了就必须是 地址/前缀 形式的 IPv6 网段 */
function poolRule(ipv6: boolean) {
  return (_rule: unknown, value: string | undefined) => {
    const text = (value ?? "").trim();
    if (!text || !ipv6) return Promise.resolve();
    const [addr, bits] = text.split("/");
    if (!isIPv6(addr) || Number(bits) < 0 || Number(bits) > 128) {
      return Promise.reject(
        new Error("请输入合法的 IPv6 网段，例如 fd00:abcd::/64"),
      );
    }
    return Promise.resolve();
  };
}

export default function ConfigIPv6Fields({
  status,
}: {
  /** 守护进程实际生效状态（用于展示 IPv6 / 试验特性的运行时事实） */
  status?: DockerDaemonStatus | null;
}) {
  const form = Form.useFormInstance();
  const ipv6 = Form.useWatch<boolean | undefined>("ipv6", form) === true;
  const itemOf = (key: string) => status?.items?.find((it) => it.key === key);
  // 两个字段的版本差异只体现在说明上：ip6tables 在各版本都可用，只是 26 上
  // 需搭配 experimental；experimental 自 27 起废弃（仍可用）。因此这里只取
  // 说明与废弃标记用于提示，不据此禁用开关 —— 只有版本「不支持」才该禁用。
  const ip6tables = itemVersionOf(status, "ip6tables");
  const experimental = itemVersionOf(status, "experimental");

  return (
    <>
      <Divider orientation="horizontal" plain>
        IPv6
      </Divider>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="开启后需重启 Docker 才生效"
        description="daemon 启用 IPv6 后，面板里新建的网络才能启用 IPv6 地址族。地址池建议用 ULA 私网段（如 fd00:abcd::/64），无需向运营商申请；关闭 IPv6 时会一并清除地址池与 ip6tables 配置。Docker 27 起 ip6tables 默认开启且无需 experimental，26 上启用 IPv6 相关能力则需同时打开 experimental。"
      />
      <Row gutter={16}>
        <Col span={8}>
          <Form.Item
            label={
              <Space>
                启用 IPv6
                <DaemonStatusTag item={itemOf("ipv6")} />
              </Space>
            }
            name="ipv6"
            valuePropName="checked"
            tooltip="对应 daemon.json 的 ipv6"
          >
            <Switch />
          </Form.Item>
        </Col>
        <Col span={8}>
          <Form.Item
            label="新建网络默认 IPv6"
            name="enable-ipv6"
            valuePropName="checked"
            tooltip="对应 enable-ipv6；不勾选时跟随上面的开关"
          >
            <Switch disabled={!ipv6} />
          </Form.Item>
        </Col>
        <Col span={8}>
          <Form.Item
            label={
              <Space>
                ip6tables
                <DaemonStatusTag item={itemOf("ip6tables")} />
              </Space>
            }
            name="ip6tables"
            valuePropName="checked"
            tooltip={
              ip6tables.note ||
              "用 ip6tables 下发 IPv6 的 NAT 与网络隔离规则（Docker 27 起默认开启）"
            }
          >
            <Switch disabled={!ipv6 || ip6tables.applicable === false} />
          </Form.Item>
        </Col>
      </Row>
      <Row gutter={16}>
        <Col span={12}>
          <Form.Item
            label="IPv6 地址池"
            name="fixed-cidr-v6"
            tooltip="固定分配给默认 bridge 网络的 IPv6 网段"
            rules={[{ validator: poolRule(ipv6) }]}
          >
            <Input
              placeholder="fd00:abcd::/64"
              disabled={!ipv6}
              className="pm-mono"
            />
          </Form.Item>
        </Col>
        <Col span={12}>
          <Form.Item
            label={
              <Space>
                试验特性
                <DaemonStatusTag item={itemOf("experimental")} />
                {experimental.deprecated ? (
                  <Tooltip title={experimental.note}>
                    <span style={{ color: "#d46b08", fontSize: 12 }}>
                      （27 起已废弃）
                    </span>
                  </Tooltip>
                ) : null}
              </Space>
            }
            name="experimental"
            valuePropName="checked"
            tooltip={
              experimental.note ||
              "对应 daemon.json 的 experimental；Docker 27 起 IPv6 / ip6tables 不再需要它"
            }
          >
            <Switch disabled={!experimental.applicable} />
          </Form.Item>
        </Col>
      </Row>
    </>
  );
}
