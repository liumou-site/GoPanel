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
import TermHint from "@/components/TermHint";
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
      <TermHint
        summary="本页管的是「我怎么连出去」：保存从本机发起 SSH 连接时要用的私钥文件（~/.ssh 下），可在线生成、导入、下载与备份。"
        terms={[
          {
            name: "私钥",
            desc: "密钥对中必须保密的那一半，持有它才能证明「我就是被授权的那个客户端」，泄露等于身份被冒用。",
          },
          {
            name: "口令（Passphrase）",
            desc: "给私钥文件再加一层加密，使用时需输入；创建 / 导入时填写的口令会被面板加密托管，之后可在密钥详情中查看与复制。",
          },
          {
            name: "公钥(.pub)",
            desc: "由私钥派生的公开部分，用来提供给别人写进对方服务器的 authorized_keys —— 即本页与「密钥管理」的对接点。",
          },
        ]}
        distinction={
          <>
            「密钥管理」管服务端允许谁登录（authorized_keys
            里的公钥），本页管客户端自己持有的私钥；同一对密钥可能出现这两边。
            本页的私钥落盘在服务器上，请务必设置口令并限制读取权限。
          </>
        }
      />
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
        pagination={{ pageSize: 20, hideOnSinglePage: true }}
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
