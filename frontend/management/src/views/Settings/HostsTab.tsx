/**
 * 系统设置 — 主机 hosts（/etc/hosts）管理
 *
 * 行模型与后端一致：解析记录（entry）结构化编辑（启用 / IP / 主机名 / 备注），
 * 注释与空行（raw）原样保留；保存整表回传，后端先备份再原子写回。
 */
import {
  Alert,
  Button,
  Card,
  Input,
  Space,
  Switch,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import {
  MinusCircleOutlined,
  PlusOutlined,
  SaveOutlined,
} from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getHostsSettings, saveHostsSettings } from "@/api/hosts_settings";
import type { HostLine, HostsView } from "@/types/manager/settings/hosts";
import { reportError } from "@/utils/error";

const IP_IPV4_PATTERN =
  /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$/;
const IP_IPV6_PATTERN = /^[0-9a-fA-F:]+$/;
const HOSTNAME_PATTERN = /^[a-zA-Z0-9_.-]+$/;

export default function HostsTab() {
  const [view, setView] = useState<HostsView | null>(null);
  const [lines, setLines] = useState<HostLine[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getHostsSettings();
      setView(res);
      setLines(res.lines ?? []);
    } catch (e) {
      message.error(reportError(e, "读取 hosts"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const patch = (idx: number, part: Partial<HostLine>) => {
    setLines((prev) => prev.map((l, i) => (i === idx ? { ...l, ...part } : l)));
  };
  const remove = (idx: number) => {
    setLines((prev) => prev.filter((_, i) => i !== idx));
  };
  const addEntry = () => {
    setLines((prev) => [
      ...prev,
      { kind: "entry", enabled: true, ip: "", hostnames: [""], comment: "" },
    ]);
  };
  const addRaw = () => {
    setLines((prev) => [...prev, { kind: "raw", raw: "# " }]);
  };

  const save = async () => {
    setSaving(true);
    try {
      const res = await saveHostsSettings({ lines });
      setView(res);
      setLines(res.lines ?? []);
      message.success("hosts 已保存（原文件备份为 /etc/hosts.gopanel.bak）");
    } catch (e) {
      message.error(reportError(e, "保存 hosts"));
    } finally {
      setSaving(false);
    }
  };

  const entryCount = lines.filter((l) => l.kind === "entry").length;

  return (
    <Card
      title="Hosts 解析（/etc/hosts）"
      loading={loading}
      extra={
        <Space>
          <Button icon={<PlusOutlined />} onClick={addEntry}>
            添加解析记录
          </Button>
          <Button icon={<PlusOutlined />} onClick={addRaw}>
            添加注释行
          </Button>
          <Button
            type="primary"
            icon={<SaveOutlined />}
            loading={saving}
            onClick={save}
            disabled={!view?.writable}
          >
            保存
          </Button>
        </Space>
      }
    >
      {view && !view.writable && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          message="当前面板进程对 /etc/hosts 没有写权限，保存将被拒绝（宿主机安装形态以 root 运行时才有写权限）"
        />
      )}
      {(view?.warnings?.length ?? 0) > 0 && (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 12 }}
          message={view?.warnings?.join("；")}
        />
      )}
      <Typography.Paragraph type="secondary" style={{ fontSize: 12 }}>
        文件：{view?.path ?? "/etc/hosts"} · 解析记录 {entryCount} 条 ·
        注释与空行原样保留 · 每次保存自动备份为 /etc/hosts.gopanel.bak
      </Typography.Paragraph>

      <Space direction="vertical" size={6} style={{ width: "100%" }}>
        {lines.map((line, idx) =>
          line.kind === "entry" ? (
            <Space.Compact key={idx} style={{ width: "100%" }} block>
              <Tooltip title="启用（禁用 = 行首注释保留）">
                <Space style={{ paddingInline: 8 }}>
                  <Switch
                    size="small"
                    checked={line.enabled}
                    onChange={(v) => patch(idx, { enabled: v })}
                    aria-label="启用该解析记录"
                  />
                </Space>
              </Tooltip>
              <Input
                style={{ width: 180 }}
                placeholder="IP 地址"
                value={line.ip}
                status={
                  line.ip !== "" &&
                  !IP_IPV4_PATTERN.test(line.ip ?? "") &&
                  !IP_IPV6_PATTERN.test(line.ip ?? "")
                    ? "error"
                    : undefined
                }
                onChange={(e) => patch(idx, { ip: e.target.value })}
              />
              <Input
                style={{ width: 320 }}
                placeholder="主机名（多个用空格分隔）"
                value={(line.hostnames ?? []).join(" ")}
                status={
                  (line.hostnames ?? []).some(
                    (h) => h !== "" && !HOSTNAME_PATTERN.test(h),
                  )
                    ? "error"
                    : undefined
                }
                onChange={(e) =>
                  patch(idx, {
                    hostnames: e.target.value
                      .split(/\s+/)
                      .filter((h) => h !== ""),
                  })
                }
              />
              <Input
                style={{ width: 220 }}
                placeholder="备注（可选）"
                value={line.comment ?? ""}
                onChange={(e) => patch(idx, { comment: e.target.value })}
              />
              <Button
                icon={<MinusCircleOutlined />}
                danger
                type="text"
                onClick={() => remove(idx)}
                aria-label="删除该行"
              />
            </Space.Compact>
          ) : (
            <Space.Compact key={idx} style={{ width: "100%" }} block>
              <Space style={{ paddingInline: 8 }}>
                <Tag>注释 / 空行</Tag>
              </Space>
              <Input
                value={line.raw}
                onChange={(e) => patch(idx, { raw: e.target.value })}
              />
              <Button
                icon={<MinusCircleOutlined />}
                danger
                type="text"
                onClick={() => remove(idx)}
                aria-label="删除该行"
              />
            </Space.Compact>
          ),
        )}
      </Space>
      {lines.length === 0 && !loading && (
        <Typography.Paragraph type="secondary" style={{ marginTop: 12 }}>
          当前没有内容，点击「添加解析记录」开始。
        </Typography.Paragraph>
      )}
    </Card>
  );
}
