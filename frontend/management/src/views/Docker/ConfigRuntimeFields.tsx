/**
 * Docker 配置 Tab 的「网络 / 存储 / 资源」区块。
 *
 * 从 ConfigTab 拆出：这一组字段的共同点是**写错会让 dockerd 起不来**
 * （存储驱动与文件系统不匹配、地址池切不出子网），因此它们的校验规则、
 * 互斥关系（地址池 vs bip）与联动（没有地址池就不显示 size）都集中在这里，
 * 不与上方的常规开关混在一起。
 *
 * 每个字段旁挂 DaemonStatusTag：标签上直接写「配置值 / 实际生效值」，
 * 用户不用去别处对照。
 */
import {
  Alert,
  Col,
  Divider,
  Form,
  Input,
  InputNumber,
  Row,
  Select,
  Space,
} from "antd";
import type { RuleRender } from "antd/es/form";
import type { DockerDaemonStatus } from "@/types/docker/response";
import { isIPv4 } from "@/utils/netLiteral";
import DaemonStatusTag from "./DaemonStatusTag";

/** 存储驱动候选（与后端 validateStorageDriver 的枚举同源） */
const STORAGE_DRIVERS = [
  { value: "overlay2", label: "overlay2（推荐）" },
  { value: "fuse-overlayfs", label: "fuse-overlayfs" },
  { value: "btrfs", label: "btrfs" },
  { value: "zfs", label: "zfs" },
  { value: "devicemapper", label: "devicemapper" },
  { value: "vfs", label: "vfs（慢，仅排障用）" },
];

/** 网段校验：留空放行，填了必须是 地址/前缀 形式的 IPv4 网段 */
function ipv4CidrRule(_rule: unknown, value: string | undefined) {
  const text = (value ?? "").trim();
  if (!text) return Promise.resolve();
  const [addr, bits] = text.split("/");
  if (!isIPv4(addr) || Number(bits) < 0 || Number(bits) > 32) {
    return Promise.reject(
      new Error("请输入合法的 IPv4 网段，例如 10.20.0.0/16"),
    );
  }
  return Promise.resolve();
}

/** bip 校验：地址/前缀 或单地址（Docker 允许不带前缀） */
function bipRule(_rule: unknown, value: string | undefined) {
  const text = (value ?? "").trim();
  if (!text) return Promise.resolve();
  const [addr, bits] = text.split("/");
  if (
    !isIPv4(addr) ||
    (bits !== undefined && (Number(bits) < 0 || Number(bits) > 32))
  ) {
    return Promise.reject(
      new Error("请输入合法的 IPv4 地址，例如 172.17.0.1/16"),
    );
  }
  return Promise.resolve();
}

/**
 * 地址池与 bip 互斥校验（跨字段）。
 *
 * 这两项都在配「容器网络从哪段地址取 IP」：同时写进 daemon.json 时行为随
 * Docker 版本而异（有的 bip 压过地址池，有的直接报冲突）。后端已经在写盘前
 * 拦截，前端这里再拦一道是为了**把错误落在具体字段上**，而不是等提交后
 * 收到一句 400 —— 提交被拦下的位置越靠近输入，改起来越省事。
 *
 * 用 antd 的「函数式 rule」拿 getFieldValue（而不是 useFormInstance 钩子）：
 * 规则在表单实例上下文里求值，既拿到另一个字段的值，也不必把这些规则挤进组件体。
 */
function poolConflictRule(
  otherField: "default-address-pool" | "bip",
): RuleRender {
  return (form) => ({
    validator(_rule, value) {
      const text = String(value ?? "").trim();
      const other = String(form.getFieldValue(otherField) ?? "").trim();
      if (text && other) {
        return Promise.reject(new Error("默认地址池与 bip 互斥，只能配置一个"));
      }
      return Promise.resolve();
    },
  });
}

/** ulimit 取值校验：数字或 软限制/硬限制 */
function ulimitRule(_rule: unknown, value: string | undefined) {
  const text = (value ?? "").trim();
  if (!text) return Promise.resolve();
  if (!/^\d+(\/\d+)?$/.test(text)) {
    return Promise.reject(
      new Error("请输入数字或 软限制/硬限制，例如 65535 或 1024/65535"),
    );
  }
  return Promise.resolve();
}

export default function ConfigRuntimeFields({
  status,
}: {
  /** 守护进程实际生效状态（用于展示配置值与实际值的对照） */
  status?: DockerDaemonStatus | null;
}) {
  const form = Form.useFormInstance();
  const pool = (
    Form.useWatch<string | undefined>("default-address-pool", form) ?? ""
  ).trim();
  const itemOf = (key: string) => status?.items?.find((it) => it.key === key);

  return (
    <>
      <Divider orientation="horizontal" plain>
        存储与网络
      </Divider>
      <Alert
        type="warning"
        showIcon
        style={{ marginBottom: 12 }}
        message="这几项写错会让 Docker 起不来"
        description="存储驱动必须与数据目录所在文件系统匹配（如数据在 ext4 上就不要选 btrfs）；地址池与 bip 只能配一个，同时填写会被拦截保存；改动后需重启 Docker 才会生效。"
      />
      <Row gutter={16}>
        <Col span={8}>
          <Form.Item
            label={
              <Space>
                存储驱动
                <DaemonStatusTag item={itemOf("storage-driver")} />
              </Space>
            }
            name="storage-driver"
            tooltip="留空则由 Docker 自动选择（通常 overlay2）"
          >
            <Select
              allowClear
              placeholder="自动选择"
              options={STORAGE_DRIVERS}
            />
          </Form.Item>
        </Col>
        <Col span={8}>
          <Form.Item
            label={
              <Space>
                默认地址池
                <DaemonStatusTag item={itemOf("default-address-pool")} />
              </Space>
            }
            name="default-address-pool"
            tooltip="容器网络从哪段地址分配 IP；与 bip 二选一"
            rules={[{ validator: ipv4CidrRule }, poolConflictRule("bip")]}
          >
            <Input placeholder="10.20.0.0/16" />
          </Form.Item>
        </Col>
        <Col span={8}>
          <Form.Item
            label="子网前缀长度"
            name="default-address-pool-size"
            tooltip="每个容器网络从地址池切出的子网大小，需大于地址池自身的前缀"
          >
            <InputNumber
              min={1}
              max={32}
              style={{ width: "100%" }}
              disabled={!pool}
              placeholder="24"
            />
          </Form.Item>
        </Col>
      </Row>
      <Row gutter={16}>
        <Col span={8}>
          <Form.Item
            label={
              <Space>
                默认网桥地址（bip）
                <DaemonStatusTag item={itemOf("default-address-pool")} />
              </Space>
            }
            name="bip"
            tooltip="直接指定默认 bridge 网络的网关；与地址池二选一"
            rules={[
              { validator: bipRule },
              poolConflictRule("default-address-pool"),
            ]}
          >
            <Input placeholder="172.17.0.1/16" />
          </Form.Item>
        </Col>
        <Col span={8}>
          <Form.Item label="最大并行下载数" name="max-concurrent-downloads">
            <InputNumber
              min={1}
              max={100}
              style={{ width: "100%" }}
              placeholder="3"
            />
          </Form.Item>
        </Col>
        <Col span={8}>
          <Form.Item label="最大并行上传数" name="max-concurrent-uploads">
            <InputNumber
              min={1}
              max={100}
              style={{ width: "100%" }}
              placeholder="5"
            />
          </Form.Item>
        </Col>
      </Row>

      <Divider orientation="horizontal" plain>
        容器资源限制
      </Divider>
      <Row gutter={16}>
        <Col span={12}>
          <Form.Item
            label={
              <Space>
                最大打开文件数（nofile）
                <DaemonStatusTag item={itemOf("default-ulimits")} />
              </Space>
            }
            name="ulimit-nofile"
            tooltip="容器默认 nofile 限制，可写 65535 或 1024/65535"
            rules={[{ validator: ulimitRule }]}
          >
            <Input placeholder="1024/65535" />
          </Form.Item>
        </Col>
        <Col span={12}>
          <Form.Item
            label="最大进程数（nproc）"
            name="ulimit-nproc"
            tooltip="容器默认 nproc 限制"
            rules={[{ validator: ulimitRule }]}
          >
            <Input placeholder="4096/65535" />
          </Form.Item>
        </Col>
      </Row>
    </>
  );
}
