/** 安装向导第 2 步：选择容器网络（默认 = 引擎默认网络，binary / package 无此步）。 */
import { useEffect, useState } from "react";
import { Alert, Card, Radio, Typography } from "antd";
import { getDockerNetworks } from "@/api/container";
import { getDockerRuntime } from "@/api/container_engine";
import type { DockerNetworkItem } from "@/types/container/response";

interface Props {
  value: string;
  onChange: (value: string) => void;
}

/** 安装网络选择：默认项为引擎默认网络；gopanel-net 由面板在安装时按引擎创建，
 * 未必已存在于网络列表，因此作为固定选项展示；内置网络（bridge/host/none）
 * 不能作为 external 引用，从可选项中剔除。 */
export default function InstallNetworkStep({ value, onChange }: Props) {
  const [rows, setRows] = useState<DockerNetworkItem[]>([]);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    let alive = true;
    getDockerRuntime()
      .then((runtime) => {
        if (!alive) return undefined;
        return getDockerNetworks({ endpoint: runtime.endpoint }).then(
          (rows) => {
            if (alive) {
              setRows(rows.filter((item) => !item.builtin));
            }
            return undefined;
          },
        );
      })
      .catch(() => {
        // 引擎不可达时列表保持为空，仍可选择默认网络或 gopanel-net。
        if (alive) setRows([]);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, []);

  return (
    <Card loading={loading}>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="选择容器网络"
        description="默认使用引擎默认网络（compose 项目网络）。选择自定义网络时，编排将以 external 方式引用并接入全部服务；网络不存在时安装会在「准备容器网络」步骤报错。"
      />
      <Radio.Group
        value={value}
        onChange={(e) => onChange(e.target.value as string)}
        style={{ display: "grid", gap: 12 }}
      >
        <Radio value="">
          <Typography.Text strong>引擎默认网络</Typography.Text>
          <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
            使用引擎默认 bridge 与 compose 项目网络，最简单、兼容性最好
          </Typography.Paragraph>
        </Radio>
        <Radio value="gopanel-net">
          <Typography.Text strong>
            gopanel-net（面板自定义网络）
          </Typography.Text>
          <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
            面板按引擎自动创建的固定网段；同一引擎上安装的多个应用可互相访问
          </Typography.Paragraph>
        </Radio>
        {rows.map((item) => (
          <Radio key={`${item.endpoint}::${item.name}`} value={item.name}>
            <Typography.Text strong>{item.name}</Typography.Text>
            <Typography.Text type="secondary">
              {" "}
              （{item.driver}
              {item.subnets?.length ? ` · ${item.subnets.join(" / ")}` : ""}）
            </Typography.Text>
          </Radio>
        ))}
      </Radio.Group>
    </Card>
  );
}
