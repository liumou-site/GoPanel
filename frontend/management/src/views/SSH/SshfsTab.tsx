/**
 * SSHFS 挂载管理标签页。
 *
 * 需求口径：允许添加挂载配置（支持免密 / 私钥 / 密码认证）；面板启动
 * （设备重启后）先检查远程主机连通与远程目录存在——存在才挂载，不存在
 * 不挂载，原因在列表「原因」列直接可见，并通过站内通知主动触达。
 * 操作：新增 / 编辑 / 删除 / 检查 / 挂载 / 卸载。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Space, Table, message } from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  checkSSHFSMount,
  createSSHFSMount,
  deleteSSHFSMount,
  getSSHFS,
  getSSHFSMounts,
  mountSSHFS,
  unmountSSHFS,
  updateSSHFSMount,
} from "@/api/sshfs";
import type {
  SSHFSCheckStep,
  SSHFSMount,
  SSHFSMountUpsert,
  SSHFSTools,
} from "@/types/sshfs";
import { appModal } from "@/utils/themeModal";
import { reportError } from "@/utils/error";
import TermHint from "@/components/TermHint";
import SshfsCheckResultModal from "./SshfsCheckResultModal";
import SshfsFormModal from "./SshfsFormModal";
import { buildSshfsColumns } from "./sshfsColumns";
import "./ssh.css";

export default function SshfsTab() {
  const [list, setList] = useState<SSHFSMount[]>([]);
  const [tools, setTools] = useState<SSHFSTools | null>(null);
  const [loading, setLoading] = useState(false);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<SSHFSMount | null>(null);
  const [actingId, setActingId] = useState("");
  const [checkResult, setCheckResult] = useState<{
    name: string;
    steps: SSHFSCheckStep[];
  } | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [mountsRes, toolsRes] = await Promise.all([
        getSSHFSMounts(),
        getSSHFS().catch(() => null),
      ]);
      setList(mountsRes.list || []);
      setTools(toolsRes);
    } catch (err) {
      message.error(reportError(err, "读取 SSHFS 挂载列表失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const doAction = async (
    record: SSHFSMount,
    action: "check" | "mount" | "unmount",
  ) => {
    setActingId(`${record.id}-${action}`);
    try {
      if (action === "check") {
        const res = await checkSSHFSMount(record.id);
        // 分步明细弹窗（后端原文）；toast 用后端落库结论
        setCheckResult({
          name: res.mount.name || record.name,
          steps: res.steps,
        });
        message.success(res.mount.reason || "检查完成");
      } else {
        const fn = action === "mount" ? mountSSHFS : unmountSSHFS;
        const updated = await fn(record.id);
        message.success(
          updated.reason || (action === "mount" ? "挂载成功" : "已卸载"),
        );
      }
      await load();
    } catch (err) {
      // 失败结论已落库（原因列可见），刷新列表呈现
      message.error(reportError(err, "操作失败"));
      await load();
    } finally {
      setActingId("");
    }
  };

  const remove = (record: SSHFSMount) => {
    appModal().confirm({
      title: "删除该 SSHFS 挂载配置？",
      content: `将删除 ${record.name || record.remote_dir} 的配置；挂载点处于挂载状态时需先卸载`,
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await deleteSSHFSMount(record.id);
          message.success("配置已删除");
          await load();
        } catch (err) {
          message.error(reportError(err, "删除失败"));
        }
      },
    });
  };

  const save = async (
    id: number | null,
    payload: SSHFSMountUpsert,
  ): Promise<boolean> => {
    try {
      if (id === null) {
        await createSSHFSMount(payload);
        message.success("配置已创建，可点「检查」验证后挂载");
      } else {
        await updateSSHFSMount(id, payload);
        message.success("配置已更新");
      }
      await load();
      return true;
    } catch (err) {
      message.error(reportError(err, "保存失败"));
      return false;
    }
  };

  const columns = buildSshfsColumns({
    actingId,
    doAction: (r, action) => void doAction(r, action),
    edit: setEditing,
    remove,
  });

  return (
    <div>
      <TermHint
        summary="把远程主机的目录经 SSHFS 挂到本机：面板启动（设备重启后）先检查远程主机连通与目录存在，通过才自动挂载；不通过则不挂载并把原因记在列表里，同时推送站内通知。"
        terms={[
          {
            name: "SSHFS",
            desc: "基于 SSH 的文件系统：远端目录经加密通道映射为本机挂载点，读写即远程读写。",
          },
          {
            name: "免密认证",
            desc: "本机默认密钥已加入对端 authorized_keys 即可；也支持指定私钥文件或密码（密码加密托管在面板）。",
          },
          {
            name: "开机检查",
            desc: "面板启动（设备重启后）对启用配置逐条检查：主机连通 + 远程目录存在才挂载，否则记录原因不挂载并通知。",
          },
        ]}
        distinction={
          <>
            「密钥管理 / 私钥」管的是本机的 SSH 凭据，本页管的是
            <b>怎么把远程目录挂进来</b>
            ：免密场景直接用本机默认密钥，指定私钥 / 密码时按配置执行。
          </>
        }
      />
      {tools && !tools.ok ? (
        <Alert
          type="error"
          showIcon
          message="本机依赖不齐备，无法挂载"
          description={tools.reason}
          style={{ marginBottom: 12 }}
        />
      ) : null}
      <Space className="ssh-toolbar" wrap>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setCreating(true)}
        >
          新增挂载
        </Button>
        <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>
          刷新
        </Button>
      </Space>
      <Table<SSHFSMount>
        rowKey="id"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={list}
        pagination={{ pageSize: 20, hideOnSinglePage: true }}
        locale={{ emptyText: "暂无 SSHFS 挂载配置，点击「新增挂载」创建" }}
      />
      <SshfsFormModal
        open={creating || editing !== null}
        record={editing}
        onClose={() => {
          setCreating(false);
          setEditing(null);
        }}
        onSave={save}
      />
      <SshfsCheckResultModal
        open={checkResult !== null}
        name={checkResult?.name || ""}
        steps={checkResult?.steps || []}
        onClose={() => setCheckResult(null)}
      />
    </div>
  );
}
