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
 * 用户不用去别处对照。取值与校验规则见 daemonAdvancedFields.ts。
 */
import { Alert, Col, Form, Input, InputNumber, Row, Select, Space } from "antd";
import type { DockerDaemonStatus } from "@/types/container/response";
import {
  bipRule,
  ipv4CidrRule,
  poolConflictRule,
  storageDriverNote,
  storageDriverOptions,
  ulimitRule,
} from "./daemonAdvancedFields";
import DaemonStatusTag from "./DaemonStatusTag";
import { itemTip } from "./daemonItemMeta";
import { FIELD_COL, HALF_COL, ROW_GUTTER, WIDE_COL } from "./configGrid";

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
        title="高级配置：改错会让 Docker 起不来"
        description="这里的存储驱动 / 地址池 / ulimit 都是「写错就不是配置不生效、而是全机容器停摆」的项，因此默认收起。保存时会在写盘前校验，重启前还会再预检一次；改动需重启 Docker 才会生效。"
      />
      <Row gutter={ROW_GUTTER}>
        <Col {...FIELD_COL}>
          <Form.Item
            label={
              <Space>
                数据根目录
                <DaemonStatusTag item={itemOf("data-root")} />
              </Space>
            }
            name="data-root"
            tooltip={itemTip("data-root")}
          >
            <Input placeholder="/var/lib/docker" className="pm-mono" />
          </Form.Item>
        </Col>
        <Col {...WIDE_COL}>
          <Form.Item
            label={
              <Space>
                存储驱动
                <DaemonStatusTag item={itemOf("storage-driver")} />
              </Space>
            }
            name="storage-driver"
            tooltip={itemTip("storage-driver")}
            extra={storageDriverNote(status, dataRoot, probedRoot)}
          >
            {driverField}
          </Form.Item>
        </Col>
      </Row>
      <Row gutter={ROW_GUTTER}>
        <Col {...FIELD_COL}>
          <Form.Item
            label={
              <Space>
                默认地址池
                <DaemonStatusTag item={itemOf("default-address-pool")} />
              </Space>
            }
            name="default-address-pool"
            tooltip={itemTip("default-address-pool")}
            rules={[{ validator: ipv4CidrRule }, poolConflictRule("bip")]}
          >
            <Input placeholder="10.20.0.0/16" />
          </Form.Item>
        </Col>
        <Col {...FIELD_COL}>
          <Form.Item
            label="子网前缀长度"
            name="default-address-pool-size"
            tooltip={itemTip("default-address-pool-size")}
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
        <Col {...FIELD_COL}>
          <Form.Item
            label={
              <Space>
                默认网桥地址（bip）
                <DaemonStatusTag item={itemOf("default-address-pool")} />
              </Space>
            }
            name="bip"
            tooltip={itemTip("bip")}
            rules={[
              { validator: bipRule },
              poolConflictRule("default-address-pool"),
            ]}
          >
            <Input placeholder="172.17.0.1/16" />
          </Form.Item>
        </Col>
      </Row>
      <Row gutter={ROW_GUTTER}>
        <Col {...HALF_COL}>
          <Form.Item
            label="最大并行下载数"
            name="max-concurrent-downloads"
            tooltip={itemTip("max-concurrent-downloads")}
          >
            <InputNumber
              min={1}
              max={32}
              style={{ width: "100%" }}
              placeholder="8"
            />
          </Form.Item>
        </Col>
        <Col {...HALF_COL}>
          <Form.Item
            label="最大并行上传数"
            name="max-concurrent-uploads"
            tooltip={itemTip("max-concurrent-uploads")}
          >
            <InputNumber
              min={1}
              max={100}
              style={{ width: "100%" }}
              placeholder="5"
            />
          </Form.Item>
        </Col>
      </Row>
      <Row gutter={ROW_GUTTER}>
        <Col {...HALF_COL}>
          <Form.Item
            label={
              <Space>
                最大打开文件数（nofile）
                <DaemonStatusTag item={itemOf("default-ulimits")} />
              </Space>
            }
            name="ulimit-nofile"
            tooltip={itemTip("ulimit-nofile")}
            rules={[{ validator: ulimitRule }]}
          >
            <Input placeholder="1024/65535" />
          </Form.Item>
        </Col>
        <Col {...HALF_COL}>
          <Form.Item
            label="最大进程数（nproc）"
            name="ulimit-nproc"
            tooltip={itemTip("ulimit-nproc")}
            rules={[{ validator: ulimitRule }]}
          >
            <Input placeholder="4096/65535" />
          </Form.Item>
        </Col>
      </Row>
    </>
  );
}
