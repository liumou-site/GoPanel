/** 引擎管理 — 用户级（非 root）Kiri / Podman 引擎的添加与移除。
 *
 * 面板不创建系统用户：下拉仅列出宿主机已有可登录用户。添加时先探测
 * 对应 socket；未初始化则面板以该用户落地用户级 systemd 服务并启动
 * （Kiri → kiri.service；Podman → linger + podman.socket），随后重新探测后纳管。
 * 纳管后的引擎出现在「本机引擎」列表，可设为默认引擎，并参与多引擎聚合与按端点操作。
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Form, Select, Space, Table, Typography, message } from "antd";
import { PlusOutlined, DeleteOutlined } from "@ant-design/icons";
import {
  addUserContainerEngine,
  listContainerEngineUsers,
  removeUserContainerEngine,
} from "@/api/container_engine";
import type {
  ContainerEngineKind,
  UserEngineEntry,
} from "@/types/manager/settings/container_engine";
import { reportError } from "@/utils/error";

interface Props {
  /** 纳管列表 */
  engines: UserEngineEntry[];
  /** 添加 / 删除成功后通知父级刷新引擎候选 */
  onChanged: () => void;
}

/** 客户端提示的端点形态（uid 由后端推导，这里只给约定格式说明） */
const ENDPOINT_HINT: Record<string, string> = {
  kiri: "~/.kiri/run/docker.sock（该用户 HOME 下）",
  podman: "/run/user/<uid>/podman/podman.sock",
};

export default function UserEngineSection({ engines, onChanged }: Props) {
  const [kind, setKind] = useState<ContainerEngineKind>("podman");
  const [username, setUsername] = useState<string>();
  const [users, setUsers] = useState<string[]>([]);
  const [adding, setAdding] = useState(false);
  const [removing, setRemoving] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    listContainerEngineUsers()
      .then((users) => {
        if (alive) setUsers(users);
      })
      .catch(() => {
        // 用户列表读取失败不阻塞页面：仍可手输用户名场景不存在，下拉为空即可。
        if (alive) setUsers([]);
      });
    return () => {
      alive = false;
    };
  }, []);

  const add = useCallback(async () => {
    if (!username) {
      message.warning("请选择系统用户");
      return;
    }
    setAdding(true);
    try {
      const result = await addUserContainerEngine({ kind, username });
      message.success(
        result.initialized
          ? `已按用户 ${username} 初始化并纳管 ${kind} 引擎`
          : `已纳管 ${kind} 引擎（用户 ${username}）`,
      );
      setUsername(undefined);
      onChanged();
    } catch (err) {
      message.error(reportError(err, "添加用户级引擎失败"));
    } finally {
      setAdding(false);
    }
  }, [kind, username, onChanged]);

  const remove = useCallback(
    async (endpoint: string) => {
      setRemoving(endpoint);
      try {
        await removeUserContainerEngine(endpoint);
        message.success("已移除纳管");
        onChanged();
      } catch (err) {
        message.error(reportError(err, "移除用户级引擎失败"));
      } finally {
        setRemoving(null);
      }
    },
    [onChanged],
  );

  return (
    <Form.Item
      label={
        <span>
          用户级引擎
          <Typography.Text type="secondary">
            （非 root；Kiri / Podman）
          </Typography.Text>
        </span>
      }
      extra="仅可选择已有系统用户，面板不创建用户；引擎未初始化（socket 不可连）时，面板会以该用户落地并启动用户级服务（Kiri：kiri.service；Podman：linger + podman.socket）后再纳管"
    >
      <Space direction="vertical" style={{ width: "100%" }}>
        <Space wrap>
          <Select
            value={kind}
            onChange={setKind}
            style={{ width: 160 }}
            options={[
              { value: "podman", label: "Podman（rootless）" },
              { value: "kiri", label: "Kiri（用户态 daemon）" },
            ]}
          />
          <Select
            showSearch
            value={username}
            onChange={setUsername}
            placeholder="选择已有系统用户"
            style={{ width: 220 }}
            options={users.map((user) => ({ value: user, label: user }))}
            optionFilterProp="label"
          />
          <Typography.Text type="secondary">
            {ENDPOINT_HINT[kind] || ""}
          </Typography.Text>
          <Button
            icon={<PlusOutlined />}
            loading={adding}
            disabled={!username}
            onClick={() => void add()}
          >
            添加
          </Button>
        </Space>
        {engines.length > 0 && (
          <Table
            size="small"
            rowKey="endpoint"
            pagination={false}
            dataSource={engines}
            columns={[
              { title: "类型", dataIndex: "kind", width: 90 },
              { title: "用户", dataIndex: "owner", width: 140 },
              { title: "端点", dataIndex: "endpoint", ellipsis: true },
              {
                title: "操作",
                key: "actions",
                width: 90,
                render: (_, record) => (
                  <Button
                    size="small"
                    danger
                    icon={<DeleteOutlined />}
                    loading={removing === record.endpoint}
                    onClick={() => void remove(record.endpoint)}
                  >
                    移除
                  </Button>
                ),
              },
            ]}
          />
        )}
      </Space>
    </Form.Item>
  );
}
