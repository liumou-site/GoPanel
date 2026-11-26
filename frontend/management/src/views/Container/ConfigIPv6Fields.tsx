/**
 * Docker 配置 Tab 的 IPv6 区块：daemon 的 IPv6 开关 + 三个附属字段。
 *
 * 单独成文件的理由有两个，都不是为了拆着好看：
 *   · 附属字段（enable-ipv6 / ip6tables / 地址池）只在 daemon 开启 IPv6 后
 *     才有意义，`ipv6` 这个 watch 值因此要跨字段共享 —— 放进同一个组件里，
 *     这个约束就是局部状态；散在外层表单里，每个用到的字段都得自己 watch 一次。
 *   · 这里的字段存在**跨字段的启动约束**（见下），校验要同时看几个值，
 *     放进同一个组件里才读得清。
 *
 * 两条约束出自 dockerd 的启动检查，写错不是「配置不生效」而是「Docker 起不来、
 * 全机容器停摆」，因此在前端就挡住：
 *   · 开 IPv6 必须填地址池（fixed-cidr-v6），否则 dockerd 报
 *     "IPv6 is enabled for the default bridge, but no subnet is configured"；
 *   · 开 ip6tables 必须同时开试验特性（experimental），否则 dockerd 报
 *     "ip6tables rules are only available if experimental features are enabled"；
 *     勾选 ip6tables 时自动帮用户打开 experimental，避免手工漏勾。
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
import type { DockerDaemonStatus } from "@/types/container/response";
import { isIPv6 } from "@/utils/netLiteral";
import { useStatusColors } from "@/hooks/useStatusColors";
import DaemonStatusTag from "./DaemonStatusTag";
import { itemVersionOf } from "./useDaemonVersion";
import { itemTip } from "./daemonItemMeta";
import { FIELD_COL, HALF_COL, ROW_GUTTER } from "./configGrid";

/**
 * 地址池校验。
 *
 * 开着 IPv6 时是**必填**：空池会让 dockerd 直接拒绝启动，不能留到重启之后
 * 才告诉用户。未开 IPv6 时该字段置灰，一律放行。
 */
function poolRule(ipv6: boolean) {
  return (_rule: unknown, value: string | undefined) => {
    if (!ipv6) return Promise.resolve();
    const text = (value ?? "").trim();
    if (!text) {
      return Promise.reject(
        new Error("开启 IPv6 时必须填写地址池，例如 fd00:abcd::/64"),
      );
    }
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
  const { warningText } = useStatusColors();
  const itemOf = (key: string) => status?.items?.find((it) => it.key === key);
  // 两个字段的版本差异只体现在说明上：ip6tables 在各版本都可用，只是 26 上
  // 需搭配 experimental；experimental 自 27 起废弃（仍可用）。因此这里只取
  // 说明与废弃标记用于提示，不据此禁用开关 —— 只有版本「不支持」才该禁用。
  const ip6tables = itemVersionOf(status, "ip6tables");
  const experimental = itemVersionOf(status, "experimental");

  /**
   * 勾选 ip6tables 时自动打开试验特性。
   *
   * 这两项在 dockerd 里是绑定关系：只写 ip6tables 会让守护进程拒绝启动。
   * 与其让用户勾完再被后端拦下、或更糟地重启失败，不如在勾上的一刻就补齐 ——
   * 关掉 ip6tables 时不动 experimental，用户可能在别处真的需要它。
   */
  const syncExperimental = (checked: boolean) => {
    if (checked) form.setFieldValue("experimental", true);
  };

  return (
    <>
      <Divider orientation="horizontal" plain>
        IPv6
      </Divider>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        title="开启后需重启 Docker 才生效"
        description="daemon 启用 IPv6 后，面板里新建的网络才能启用 IPv6 地址族。地址池建议用 ULA 私网段（如 fd00:abcd::/64），无需向运营商申请；关闭 IPv6 时会一并清除地址池与 ip6tables 配置。Docker 27 起 ip6tables 默认开启且无需 experimental，26 上启用 IPv6 相关能力则需同时打开 experimental。"
      />
      <Row gutter={ROW_GUTTER}>
        <Col {...FIELD_COL}>
          <Form.Item
            label={
              <Space>
                启用 IPv6
                <DaemonStatusTag item={itemOf("ipv6")} />
              </Space>
            }
            name="ipv6"
            valuePropName="checked"
            tooltip={itemTip("ipv6")}
          >
            <Switch />
          </Form.Item>
        </Col>
        <Col {...FIELD_COL}>
          <Form.Item
            label="新建网络默认 IPv6"
            name="enable-ipv6"
            valuePropName="checked"
            tooltip={itemTip("enable-ipv6")}
          >
            <Switch disabled={!ipv6} />
          </Form.Item>
        </Col>
        <Col {...FIELD_COL}>
          <Form.Item
            label={
              <Space>
                ip6tables
                <DaemonStatusTag item={itemOf("ip6tables")} />
              </Space>
            }
            name="ip6tables"
            valuePropName="checked"
            tooltip={itemTip("ip6tables", ip6tables.note)}
          >
            <Switch
              disabled={!ipv6 || ip6tables.applicable === false}
              onChange={syncExperimental}
            />
          </Form.Item>
        </Col>
      </Row>
      <Row gutter={ROW_GUTTER}>
        <Col {...HALF_COL}>
          <Form.Item
            label="IPv6 地址池"
            name="fixed-cidr-v6"
            required={ipv6}
            tooltip={itemTip("fixed-cidr-v6")}
            rules={[{ validator: poolRule(ipv6) }]}
          >
            <Input
              placeholder="fd00:abcd::/64"
              disabled={!ipv6}
              className="pm-mono"
            />
          </Form.Item>
        </Col>
        <Col {...HALF_COL}>
          <Form.Item
            label={
              <Space>
                试验特性
                <DaemonStatusTag item={itemOf("experimental")} />
                {experimental.deprecated ? (
                  <Tooltip title={experimental.note}>
                    <span style={{ color: warningText, fontSize: 12 }}>
                      （27 起已废弃）
                    </span>
                  </Tooltip>
                ) : null}
              </Space>
            }
            name="experimental"
            valuePropName="checked"
            tooltip={itemTip("experimental", experimental.note)}
          >
            <Switch disabled={!experimental.applicable} />
          </Form.Item>
        </Col>
      </Row>
    </>
  );
}
