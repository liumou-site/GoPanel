/**
 * SSH 私钥管理标签页（交互对齐 1Panel 密钥管理）
 *
 * 管理目标用户（默认 root）~/.ssh 下的私钥文件：
 * 顶部提示生效用户；工具栏创建 / 同步；
 * 点击私钥名称弹出「详情」弹窗，按 密码 / 公钥 / 私钥 三行展示，公私钥支持复制与下载。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Empty, Space, Table, message } from "antd";
import {
  InfoCircleOutlined,
  PlusOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import {
  deleteSSHPrivateKey,
  getSSHPrivateKey,
  getSSHPrivateKeys,
} from "@/api/ssh";
import type {
  SSHEnvironment,
  SSHPrivateKey,
  SSHPrivateKeyDetailResult,
} from "@/types/ssh/response";
import { reportError } from "@/utils/error";
import CreatePrivateKeyModal from "./CreatePrivateKeyModal";
import PrivateKeyDetailModal from "./PrivateKeyDetailModal";
import { buildPrivateKeyColumns } from "./privateKeyColumns";
import "./ssh.css";

interface Props {
  env: SSHEnvironment | null;
}

export default function PrivateKeysTab({ env }: Props) {
  const [list, setList] = useState<SSHPrivateKey[]>([]);
  const [home, setHome] = useState("");
  const [loading, setLoading] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [detail, setDetail] = useState<SSHPrivateKeyDetailResult | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getSSHPrivateKeys("root");
      setList(res.list || []);
      setHome(res.home || "");
    } catch (err) {
      message.error(reportError(err, "读取私钥列表失败"));
      setList([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const openDetail = async (record: SSHPrivateKey) => {
    setDetail(null);
    try {
      const res = await getSSHPrivateKey(record.name);
      setDetail(res);
    } catch (err) {
      message.error(reportError(err, "读取私钥失败"));
    }
  };

  const remove = async (record: SSHPrivateKey) => {
    try {
      await deleteSSHPrivateKey(record.name);
      message.success("私钥已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns = buildPrivateKeyColumns({
    env,
    openDetail,
    remove,
  });

  return (
    <div>
      <Alert
        type="info"
        showIcon
        icon={<InfoCircleOutlined />}
        message={`当前密钥信息仅对用户 root 生效${home ? `（${home}/.ssh）` : ""}`}
        style={{ marginBottom: 12 }}
      />
      <Space className="ssh-toolbar" wrap>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          disabled={!env?.can_manage}
          onClick={() => setCreateOpen(true)}
        >
          创建
        </Button>
        <Button icon={<SyncOutlined />} onClick={load} loading={loading}>
          同步
        </Button>
      </Space>
      <Table<SSHPrivateKey>
        rowKey="name"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={list}
        pagination={false}
        locale={{
          emptyText: (
            <Empty description="暂无私钥，点击「创建」在线生成并保存" />
          ),
        }}
      />
      <CreatePrivateKeyModal
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        onSuccess={load}
      />
      <PrivateKeyDetailModal detail={detail} onClose={() => setDetail(null)} />
    </div>
  );
}
