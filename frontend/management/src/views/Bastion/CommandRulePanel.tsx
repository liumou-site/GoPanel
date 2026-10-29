/**
 * 敏感命令规则面板
 *
 * 预置规则内置一批高危动作，但默认不启用 —— 拦命令会改变现有习惯，
 * 开关权交给管理员。启停即时保存，下一次建立会话生效。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, message } from "antd";
import type { BastionCommandRule } from "@/types/bastion/response";
import {
  deleteCommandRule,
  getCommandRules,
  saveCommandRule,
  toggleCommandRule,
} from "@/api/bastionCommand";
import { reportError } from "@/utils/error";
import CommandRuleTable from "./CommandRuleTable";
import CommandRuleModal, {
  type CommandRuleFormValues,
} from "./CommandRuleModal";

export default function CommandRulePanel() {
  const [rows, setRows] = useState<BastionCommandRule[]>([]);
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<BastionCommandRule | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getCommandRules();
      setRows(res.list || []);
    } catch (err) {
      message.error(reportError(err, "加载敏感命令规则失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const submit = async (values: CommandRuleFormValues) => {
    try {
      await saveCommandRule({ id: editing?.id, ...values });
      message.success("规则已保存，下一次建立会话生效");
      setOpen(false);
      await load();
    } catch (err) {
      message.error(reportError(err, "保存规则失败"));
    }
  };

  const toggle = async (record: BastionCommandRule, enable: boolean) => {
    try {
      await toggleCommandRule(record.id, enable);
      await load();
    } catch (err) {
      message.error(reportError(err, "启停规则失败"));
    }
  };

  const remove = async (record: BastionCommandRule) => {
    try {
      await deleteCommandRule(record.id);
      message.success("规则已删除");
      await load();
    } catch (err) {
      message.error(reportError(err, "删除规则失败"));
    }
  };

  return (
    <>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="审计为主、拦截为辅"
        description="命令拦截尽力而为：base64 解码执行、脚本内命令、全屏程序内部命令都可能绕过。预置规则默认不启用，按需打开。"
      />
      <Button
        type="primary"
        style={{ marginBottom: 12 }}
        onClick={() => {
          setEditing(null);
          setOpen(true);
        }}
      >
        新增规则
      </Button>
      <CommandRuleTable
        rows={rows}
        loading={loading}
        onToggle={toggle}
        onEdit={(r) => {
          setEditing(r);
          setOpen(true);
        }}
        onDelete={remove}
      />
      <CommandRuleModal
        open={open}
        record={editing}
        onCancel={() => setOpen(false)}
        onSubmit={submit}
      />
    </>
  );
}
