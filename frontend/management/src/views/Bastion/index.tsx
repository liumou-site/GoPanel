/**
 * 堡垒机 SSH 主机管理
 *
 * 与「SSH 管理」（管本机/宿主机 sshd）不同，本页管理远端受管主机：
 * - 通过密钥或密码添加 SSH 主机，凭据加密托管、接口不回传明文
 * - 连通性检测：使用托管凭据实际拨号，回写在线状态
 * - 安全码防护：开启后连接主机需先校验安全码，关闭同样需要校验
 */
import { useState } from "react";
import { Alert, Table, message } from "antd";
import PageTitle from "@/components/PageTitle";
import TermHint from "@/components/TermHint";
import type { BastionHost } from "@/types/bastion/response";
import type { BastionHostFormData } from "@/types/bastion/request";
import type { BastionConnectPayload } from "@/types/bastion/request";
import { getBastionHostPassphrase } from "@/api/bastion";
import { copyToClipboard } from "@/utils/clipboard";
import { reportError } from "@/utils/error";
import { useBastion } from "@/hooks/useBastion";
import BastionStats from "./BastionStats";
import BastionToolbar from "./BastionToolbar";
import { BastionColumns } from "./BastionColumns";
import ConnectModal from "./ConnectModal";
import ExportModal from "./ExportModal";
import GroupManager from "./GroupManager";
import HostForm from "./HostForm";
import ImportModal from "./ImportModal";
import SecurityPanel from "./SecurityPanel";
import SecurityVerifyModal from "./SecurityModal";
import CommandGuard from "./CommandGuard";
import "./bastion.css";

export default function ManagerBastion() {
  const bastion = useBastion();
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<BastionHost | null>(null);
  const [gateOpen, setGateOpen] = useState(false);
  const [pendingHost, setPendingHost] = useState<BastionHost | null>(null);
  const [pendingAction, setPendingAction] = useState<"check" | "connect">(
    "check",
  );
  const [connectTarget, setConnectTarget] = useState<BastionHost | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [groupOpen, setGroupOpen] = useState(false);
  const [copyingUuid, setCopyingUuid] = useState<string | null>(null);

  /** 复制已托管的私钥口令：后端解密回传 → 写剪贴板 */
  const handleCopyPassphrase = async (record: BastionHost) => {
    setCopyingUuid(record.uuid);
    try {
      const { passphrase } = await getBastionHostPassphrase(record.uuid);
      if (!passphrase) {
        message.info("该主机未设置私钥口令");
        return;
      }
      const ok = await copyToClipboard(passphrase);
      if (ok) {
        message.success("私钥口令已复制到剪贴板");
      } else {
        message.error("复制失败，请手动复制");
      }
    } catch (err) {
      message.error(reportError(err, "读取私钥口令"));
    } finally {
      setCopyingUuid(null);
    }
  };

  const handleSubmit = async (values: BastionHostFormData) => {
    try {
      await bastion.submit(editRecord?.uuid, values);
      setFormOpen(false);
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  /** 主机未托管凭据时先弹窗输入，再发起连接 */
  const proceedConnect = (record: BastionHost) => {
    if (
      record.remember_credential === false ||
      (!record.has_password && !record.has_key)
    ) {
      setConnectTarget(record);
      return;
    }
    void bastion.connect(record);
  };

  /** 连接类操作入口：安全码开启且本次会话未通过校验时，先弹安全码 */
  const gateThen = async (record: BastionHost, action: "check" | "connect") => {
    if (await bastion.ensureSecurityPassed()) {
      if (action === "check") {
        void bastion.check(record);
      } else {
        proceedConnect(record);
      }
      return;
    }
    setPendingHost(record);
    setPendingAction(action);
    setGateOpen(true);
  };

  if (bastion.status && bastion.status.enabled === false) {
    return (
      <div>
        <PageTitle
          title="堡垒机"
          subTitle="集中托管 SSH 主机，支持密钥/密码登录与安全码防护"
        />
        <Alert
          type="warning"
          showIcon
          title="堡垒机功能未启用"
          description={
            <div>
              <p style={{ marginBottom: 8 }}>
                堡垒机当前处于关闭状态，主机管理、连接票据与 WebSocket
                终端接口均已禁用。
              </p>
              <p style={{ marginBottom: 0 }}>
                请登录宿主机后台终端修改配置文件{" "}
                <code>
                  {bastion.status.config_file || "/etc/gopanel/config.toml"}
                </code>
                ，将 <code>[bastion] enabled</code> 设为 <code>true</code>{" "}
                后保存生效（自动热加载，网页端不提供该开关）。
              </p>
            </div>
          }
        />
      </div>
    );
  }

  return (
    <div>
      <PageTitle
        title="堡垒机"
        subTitle="集中托管 SSH 主机，支持密钥/密码登录与安全码防护"
      />
      <TermHint
        summary="集中托管远端 SSH 主机：把散落各处的服务器与登录凭据收进面板，统一检测连通性、批量导入导出并审计会话。"
        terms={[
          {
            name: "私钥 / 密码",
            desc: "连接受管主机时使用的登录凭据；勾选「记住」后由面板加密托管，接口不回传明文。",
          },
          {
            name: "安全码",
            desc: "面板级的二次校验口令：开启后连接主机需先输入，防止面板被登录后直接拿走主机权限。",
          },
        ]}
        distinction={
          <>
            与「SSH 管理」相反 —— 那里管的是本机 sshd（谁能登进来），
            本页管的是从面板出发去连别的主机（去登别人）。
          </>
        }
      />
      <BastionStats status={bastion.status} />
      <SecurityPanel />
      <CommandGuard />
      {bastion.status?.security?.enabled && (
        <Alert
          className="bastion-alert"
          type="success"
          showIcon
          title="安全码防护已开启，连接主机前需校验安全码"
        />
      )}
      <BastionToolbar
        keyword={bastion.keyword}
        groups={bastion.groups}
        groupFilter={bastion.groupFilter}
        statusFilter={bastion.statusFilter}
        loading={bastion.loading}
        onKeywordChange={bastion.setKeyword}
        onGroupChange={bastion.setGroupFilter}
        onStatusChange={bastion.setStatusFilter}
        onSearch={bastion.search}
        onAdd={() => {
          setEditRecord(null);
          setFormOpen(true);
        }}
        onImport={() => setImportOpen(true)}
        onExport={() => setExportOpen(true)}
        onRefresh={() => bastion.load()}
        onManageGroups={() => setGroupOpen(true)}
      />
      <Table
        rowKey="uuid"
        loading={bastion.loading}
        columns={BastionColumns({
          checkingUuid: bastion.checkingUuid,
          connectingUuid: bastion.connectingUuid,
          copyingUuid,
          groups: bastion.groups,
          onConnect: (record) => gateThen(record, "connect"),
          onCheck: (record) => gateThen(record, "check"),
          onCopyPassphrase: (record) => void handleCopyPassphrase(record),
          onEdit: (record) => {
            setEditRecord(record);
            setFormOpen(true);
          },
          onDelete: bastion.remove,
        })}
        dataSource={bastion.rows}
        size="small"
        scroll={{ x: 960 }}
        pagination={{
          current: bastion.page,
          pageSize: bastion.pageSize,
          total: bastion.total,
          showTotal: (t) => `共 ${t} 条`,
          onChange: bastion.changePage,
        }}
      />
      <ImportModal
        open={importOpen}
        groups={bastion.groups}
        onCancel={() => setImportOpen(false)}
        onDone={() => bastion.load()}
      />
      <ExportModal
        open={exportOpen}
        filters={{
          keyword: bastion.keyword,
          group_uuid: bastion.groupFilter,
        }}
        onCancel={() => setExportOpen(false)}
      />
      <GroupManager
        open={groupOpen}
        groups={bastion.groups}
        loading={bastion.loading}
        onCancel={() => setGroupOpen(false)}
        onCreate={bastion.createGroup}
        onRename={bastion.renameGroup}
        onDelete={bastion.removeGroup}
      />
      <HostForm
        open={formOpen}
        isEdit={!!editRecord?.uuid}
        record={editRecord}
        groups={bastion.groups}
        onCancel={() => setFormOpen(false)}
        onSubmit={handleSubmit}
      />
      <SecurityVerifyModal
        open={gateOpen}
        onCancel={() => {
          setGateOpen(false);
          setPendingHost(null);
        }}
        onSuccess={() => {
          setGateOpen(false);
          if (pendingHost) {
            if (pendingAction === "check") {
              void bastion.check(pendingHost);
            } else {
              proceedConnect(pendingHost);
            }
          }
          setPendingHost(null);
        }}
      />
      <ConnectModal
        open={!!connectTarget}
        host={connectTarget}
        onCancel={() => setConnectTarget(null)}
        onSubmit={async (payload: BastionConnectPayload) => {
          const target = connectTarget;
          setConnectTarget(null);
          if (target) {
            await bastion.connect(target, payload);
          }
        }}
      />
    </div>
  );
}
