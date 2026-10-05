/**
 * SSH 私钥管理标签页（交互对齐 1Panel 密钥管理）
 *
 * 管理目标用户（默认 root）~/.ssh 下的私钥文件：
 * 顶部提示生效用户；工具栏创建 / 同步 / 批量删除；勾选多行删除；
 * 「详情」弹窗按 密码 / 公钥 / 私钥 三行展示，公私钥支持复制与下载。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Empty, Popconfirm, Space, Table, message } from "antd";
import {
  DeleteOutlined,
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
  const [selected, setSelected] = useState<string[]>([]);
  const [createOpen, setCreateOpen] = useState(false);
  const [detail, setDetail] = useState<SSHPrivateKeyDetailResult | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getSSHPrivateKeys("root");
      setList(res.list || []);
      setHome(res.home || "");
      setSelected([]);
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
    setDetailLoading(true);
    setDetail(null);
    try {
      const res = await getSSHPrivateKey(record.name);
      setDetail(res);
    } catch (err) {
      message.error(reportError(err, "读取私钥失败"));
    } finally {
      setDetailLoading(false);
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

  /** 批量删除勾选的私钥（逐个调用，失败不阻断其余） */
  const removeSelected = async () => {
    let ok = 0;
    let failed = 0;
    for (const name of selected) {
      try {
        await deleteSSHPrivateKey(name);
        ok++;
      } catch {
        failed++;
      }
    }
    if (failed > 0) {
      message.warning(`已删除 ${ok} 个，${failed} 个删除失败`);
    } else {
      message.success(`已删除 ${ok} 个私钥`);
    }
    load();
  };

  const columns = buildPrivateKeyColumns({
    env,
    detailLoading,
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
        <Popconfirm
          title={`删除选中的 ${selected.length} 个私钥？`}
          description="将连同同名公钥一并删除，删除后不可恢复"
          onConfirm={removeSelected}
          disabled={selected.length === 0 || !env?.can_manage}
        >
          <Button
            danger
            icon={<DeleteOutlined />}
            disabled={selected.length === 0 || !env?.can_manage}
          >
            删除
          </Button>
        </Popconfirm>
      </Space>
      <Table<SSHPrivateKey>
        rowKey="name"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={list}
        pagination={false}
        rowSelection={{
          selectedRowKeys: selected,
          onChange: (keys) => setSelected(keys as string[]),
          getCheckboxProps: () => ({ disabled: !env?.can_manage }),
        }}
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
