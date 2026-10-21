/**
 * SSH 密钥管理标签页
 *
 * 管理目标用户（默认 root）authorized_keys 中的公钥：
 * 查看指纹、新增公钥、启用/禁用、删除，并支持在线生成密钥对。
 */
import { useCallback, useEffect, useState } from "react";
import {
  AutoComplete,
  Button,
  Empty,
  Popconfirm,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  DeleteOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import { deleteSSHKey, getSSHKeys, toggleSSHKey } from "@/api/ssh";
import type { SSHEnvironment, SSHKey } from "@/types/ssh/response";
import { reportError } from "@/utils/error";
import TermHint from "@/components/TermHint";
import AddKeyModal from "./AddKeyModal";
import "./ssh.css";

interface Props {
  env: SSHEnvironment | null; /** SSH 运行环境信息（必填） */
  onRefreshEnv?: () => void; /** 环境信息刷新回调（可选） */
}

export default function KeysTab({ env, onRefreshEnv }: Props) {
  const [list, setList] = useState<SSHKey[]>([]);
  const [path, setPath] = useState("");
  const [loading, setLoading] = useState(false);
  const [toggling, setToggling] = useState("");
  const [addOpen, setAddOpen] = useState(false);
  // 目标用户的 authorized_keys（后端按用户读取，默认 root；可输入任意用户名）
  const [user, setUser] = useState("root");
  const [userDraft, setUserDraft] = useState("root");

  const load = useCallback(
    async (u = user) => {
      setLoading(true);
      try {
        const res = await getSSHKeys(u);
        setList(res.list || []);
        setPath(res.path || "");
      } catch (err) {
        message.error(reportError(err, "读取公钥列表失败"));
        setList([]);
      } finally {
        setLoading(false);
      }
    },
    [user],
  );

  useEffect(() => {
    load();
    // 仅首屏加载一次；切换用户由 commitUser 显式触发，避免重复请求
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  /** 提交目标用户并重新加载（输入草稿与已提交值不同才触发） */
  const commitUser = (value: string) => {
    const name = value.trim();
    if (name === "" || name === user) {
      setUserDraft(user);
      return;
    }
    setUser(name);
    setUserDraft(name);
    load(name);
  };

  const toggle = async (record: SSHKey, disabled: boolean) => {
    setToggling(record.id);
    try {
      await toggleSSHKey(user, record.id, disabled);
      message.success(disabled ? "已禁用该公钥" : "已启用该公钥");
      load();
      onRefreshEnv?.();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    } finally {
      setToggling("");
    }
  };

  const remove = async (record: SSHKey) => {
    try {
      await deleteSSHKey(user, record.id);
      message.success("公钥已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns: ColumnsType<SSHKey> = [
    {
      title: "算法",
      dataIndex: "type",
      width: 130,
      render: (value: string) => <Tag color="blue">{value}</Tag>,
    },
    {
      title: "指纹",
      dataIndex: "fingerprint",
      width: 300,
      render: (value: string) => (
        <Typography.Text className="ssh-mono" copyable>
          {value}
        </Typography.Text>
      ),
    },
    {
      title: "备注",
      dataIndex: "comment",
      render: (value: string) => value || "-",
    },
    {
      title: "公钥",
      dataIndex: "key",
      width: 260,
      render: (value: string, record) => (
        <Tooltip title={record.options ? `选项：${record.options}` : undefined}>
          <span className="ssh-mono ssh-key-text">{value}</span>
        </Tooltip>
      ),
    },
    {
      title: "状态",
      dataIndex: "disabled",
      width: 100,
      render: (disabled: boolean, record) => (
        <Switch
          size="small"
          checked={!disabled}
          loading={toggling === record.id}
          checkedChildren="启用"
          unCheckedChildren="禁用"
          disabled={!env?.can_manage}
          onChange={(checked) => toggle(record, !checked)}
        />
      ),
    },
    {
      title: "操作",
      key: "action",
      width: 90,
      render: (_: unknown, record) => (
        <Popconfirm
          title="删除该公钥？"
          description="删除后使用该密钥的客户端将无法登录"
          onConfirm={() => remove(record)}
          disabled={!env?.can_manage}
        >
          <Button
            type="link"
            danger
            size="small"
            icon={<DeleteOutlined />}
            disabled={!env?.can_manage}
          >
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];

  return (
    <div>
      <TermHint
        summary="本页管的是「谁能连进来」：把客户端的公钥写进目标用户的 authorized_keys，作为登录本机的授权凭据。"
        terms={[
          {
            name: "公钥",
            desc: "可公开分发的密钥，本质是一串授权记录，本身无法登录，只能换服务端放行对应的私钥。",
          },
          {
            name: "authorized_keys",
            desc: "服务器上记录「允许登录」的公钥清单；列表中的每一行就是一条授权，启用 / 禁用即注不注释该行。",
          },
          {
            name: "指纹",
            desc: "公钥的 SHA256 摘要，用于核对密钥是否同一把，比肉眼比对整串公钥可靠。",
          },
        ]}
        distinction={
          <>
            本页只管「已授权」的公钥，不含密钥本体：需要保管 /
            下载自己的密钥（用于登录别的主机）请到「私钥管理」；
            两个页签管的方向相反 —— 这里是别人来登本机，那里是本机去登别处。
          </>
        }
      />
      <Space className="ssh-toolbar" wrap>
        <AutoComplete
          value={userDraft}
          style={{ width: 160 }}
          placeholder="目标用户"
          options={[{ value: "root", label: "root" }]}
          onChange={setUserDraft}
          onSelect={commitUser}
          onBlur={() => commitUser(userDraft)}
        />
        <Button
          icon={<ReloadOutlined />}
          onClick={() => load()}
          loading={loading}
        >
          刷新
        </Button>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          disabled={!env?.can_manage}
          onClick={() => setAddOpen(true)}
        >
          新增公钥
        </Button>
        {path && (
          <Typography.Text type="secondary" className="ssh-mono">
            {path}
          </Typography.Text>
        )}
      </Space>
      <Table<SSHKey>
        rowKey="id"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={list}
        pagination={{ pageSize: 20, hideOnSinglePage: true }}
        locale={{
          emptyText: (
            <Empty description="暂无公钥，点击「新增公钥」添加或直接生成密钥对" />
          ),
        }}
      />
      <AddKeyModal
        open={addOpen}
        onCancel={() => setAddOpen(false)}
        onSuccess={() => {
          setAddOpen(false);
          load();
        }}
      />
    </div>
  );
}
