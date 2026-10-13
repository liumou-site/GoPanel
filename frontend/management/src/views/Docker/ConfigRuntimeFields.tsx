/**
 * Docker 配置 Tab 的「高级配置」区块（存储 / 网络 / 资源）。
 *
 * 从 ConfigTab 拆出并把出口收敛到一处：这一组字段的共同点是**改错代价大、
 * 但极少需要改** —— 存储驱动与文件系统不匹配、地址池切不出子网、ulimit
 * 写坏格式，dockerd 都会拒绝启动。既如此，就不该和镜像加速、日志这些天天
 * 碰的项平铺在一起：默认收起，要用的人点开，不用的人不必知道它们存在。
 *
 * 两条设计取向：
 *   · **存储驱动的候选由后端按数据目录所在文件系统收窄**（ext4 上根本不出现
 *     btrfs / zfs），因此这里不维护一份自己的驱动清单 —— 把不支持的选项摆出来
 *     再警告一句，说到底是「让用户去踩」；
 *   · 数据目录**也在这个区块里**（它决定文件系统，进而决定驱动候选），
 *     用户改完路径能立刻看到候选随之变化，而不是在两处之间来回切。
 *
 * 每个字段旁挂 DaemonStatusTag：标签上直接写「配置值 / 实际生效值」，
 * 用户不用去别处对照。
 */
import { Alert, Col, Form, Input, InputNumber, Row, Select, Space } from "antd";
import type { RuleRender } from "antd/es/form";
import type { DockerDaemonStatus } from "@/types/docker/response";
import { isIPv4 } from "@/utils/netLiteral";
import DaemonStatusTag from "./DaemonStatusTag";

/**
 * 存储驱动候选（后端按数据目录所在文件系统下发）。
 *
 * 不在这里写死一份清单：ext4 上给不给 btrfs，只有探测到挂载的人才说得对。
 * 后端没识别出文件系统时（detected=false）返回空列表，界面**不列候选也不拦**，
 * 用输入框让用户自己填 —— 猜一个文件系统出来比留白更糟。
 *
 * 当前值不在候选里（如历史配置写了 devicemapper）时补进去，否则 antd 的
 * Select 会把它显示成空白，用户会以为「我的配置丢了」。
 */
export function storageDriverOptions(
  status?: DockerDaemonStatus | null,
  current?: string,
): { value: string; label: string }[] {
  const capability = status?.storage_capability;
  if (!capability?.detected) return [];
  const options = capability.supported.map((driver) => ({
    value: driver.name,
    label: driver.recommended
      ? `${driver.label}（推荐）`
      : driver.note
        ? `${driver.label} — ${driver.note}`
        : driver.label,
  }));
  if (current && !options.some((opt) => opt.value === current)) {
    options.push({ value: current, label: `${current}（当前配置）` });
  }
  return options;
}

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
  // 数据目录决定文件系统，文件系统决定驱动候选。这里 watch 它，是为了让
  // 「改完路径 → 候选驱动跟着变」这件事在下次刷新状态时成立（后端按配置里的
  // data-root 探测）；当前这次渲染用的仍是上一次拿到的能力结论。
  const dataRoot = Form.useWatch<string | undefined>("data-root", form) ?? "";
  const itemOf = (key: string) => status?.items?.find((it) => it.key === key);
  const capability = status?.storage_capability;
  const probedRoot = capability?.mount_point;
  const driverOptions = storageDriverOptions(
    status,
    itemOf("storage-driver")?.configured,
  );

  /**
   * 存储驱动的展示形态。
   *
   * 三种现场给三种东西，而不是一律给下拉框：
   *   · 识别到文件系统 → 只列该文件系统支持的驱动（这是本次改动的要害）；
   *   · 没识别到 → 退回输入框，让用户自己填（不猜、也不假装知道）；
   *   · 引擎状态读不到（status 为空）→ 同上，输入框，不拦。
   */
  const driverField = capability?.detected ? (
    <Select allowClear placeholder="自动选择" options={driverOptions} />
  ) : (
    <Input
      placeholder="留空由 Docker 自动选择（通常 overlay2）"
      className="pm-mono"
    />
  );

  return (
    <>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="高级配置：改错会让 Docker 起不来"
        description="这里的存储驱动 / 地址池 / ulimit 都是「写错就不是配置不生效、而是全机容器停摆」的项，因此默认收起。保存时会在写盘前校验，重启前还会再预检一次；改动需重启 Docker 才会生效。"
      />
      <Row gutter={16}>
        <Col span={8}>
          <Form.Item
            label={
              <Space>
                数据根目录
                <DaemonStatusTag item={itemOf("data-root")} />
              </Space>
            }
            name="data-root"
            tooltip="Docker 数据存储路径；它所在文件系统决定下面能选哪些存储驱动"
          >
            <Input placeholder="/var/lib/docker" className="pm-mono" />
          </Form.Item>
        </Col>
        <Col span={16}>
          <Form.Item
            label={
              <Space>
                存储驱动
                <DaemonStatusTag item={itemOf("storage-driver")} />
              </Space>
            }
            name="storage-driver"
            tooltip="候选按数据根目录所在文件系统收窄：不支持的驱动不会出现在这里"
            extra={storageDriverNote(status, dataRoot, probedRoot)}
          >
            {driverField}
          </Form.Item>
        </Col>
      </Row>
      <Row gutter={16}>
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
      </Row>
      <Row gutter={16}>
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

/**
 * 存储驱动字段下方的说明。
 *
 * 两种时候要多说一句：
 *   · 用户刚把数据根目录改到别处 —— 候选还没跟着变（要等下次状态刷新），
 *     不说清楚的话，「为什么改完路径候选没变」就成了一个无解的问题；
 *   · 后端没识别出文件系统 —— 候选为空、退回输入框，得让用户知道原因。
 */
function storageDriverNote(
  status: DockerDaemonStatus | null | undefined,
  dataRoot: string,
  probedRoot?: string,
): string | undefined {
  const capability = status?.storage_capability;
  const configured = dataRoot.trim();
  if (
    capability?.detected &&
    configured &&
    probedRoot &&
    configured !== probedRoot
  ) {
    return `数据根目录已改为 ${configured}，保存并刷新状态后会按新目录所在文件系统重新列出候选驱动`;
  }
  return capability?.note || undefined;
}
