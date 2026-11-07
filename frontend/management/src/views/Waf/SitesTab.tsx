/** WAF 站点级设置：反向代理站点逐个开关 / 模式覆盖 */

import { Button, Select, Switch, Table, Tag, message } from "antd";
import { useCallback, useEffect, useState } from "react";
import { saveWafSite } from "@/api/waf";
import { useWaf } from "@/hooks/useWaf";
import type { WafSiteItem } from "@/types/manager/waf";
import { reportError } from "@/utils/error";

export default function SitesTab() {
  const waf = useWaf();
  const [rows, setRows] = useState<WafSiteItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await waf.listSites());
    } catch (err) {
      message.error(reportError(err, "读取站点 WAF 状态失败"));
    } finally {
      setLoading(false);
    }
  }, [waf]);

  useEffect(() => {
    void load();
  }, [load]);

  const save = async (uuid: string, patch: Partial<WafSiteItem>) => {
    setSaving(uuid);
    try {
      await saveWafSite(uuid, {
        enabled: patch.enabled ?? "on",
        mode: patch.mode ?? "detect",
      });
      message.success("站点设置已保存（应用后生效）");
      void load();
    } catch (err) {
      message.error(reportError(err, "保存站点设置失败"));
    } finally {
      setSaving(null);
    }
  };

  const typeTag = (t: string) => {
    const map: Record<string, [string, string]> = {
      reverse: ["反向代理", "blue"],
      static: ["静态网站", "green"],
      sub_site: ["子网站", "cyan"],
      tcp_udp: ["四层代理", "orange"],
    };
    const [label, color] = map[t] ?? [t, "default"];
    return <Tag color={color}>{label}</Tag>;
  };

  return (
    <div>
      <div style={{ color: "var(--text-2)", fontSize: 12, marginBottom: 12 }}>
        未开启的站点跟随全局设置；站点级开关在「应用配置」后随站点配置落盘（四层代理不适用
        WAF）。
      </div>
      <Table<WafSiteItem>
        rowKey="site_uuid"
        size="small"
        loading={loading || saving !== null}
        dataSource={rows}
        pagination={{ pageSize: 20, hideOnSinglePage: true }}
        columns={[
          { title: "站点", dataIndex: "site_name", width: 180 },
          {
            title: "类型",
            dataIndex: "site_type",
            width: 110,
            render: (v: string) => typeTag(v),
          },
          { title: "域名", dataIndex: "domain", ellipsis: true },
          { title: "端口", dataIndex: "listen_port", width: 80 },
          {
            title: "WAF",
            dataIndex: "enabled",
            width: 90,
            render: (v: string, row) => (
              <Switch
                checked={v === "on"}
                loading={saving === row.site_uuid}
                onChange={(checked) =>
                  void save(row.site_uuid, { enabled: checked ? "on" : "off" })
                }
              />
            ),
          },
          {
            title: "模式",
            dataIndex: "mode",
            width: 200,
            render: (v: string, row) => (
              <Select
                size="small"
                value={v}
                style={{ width: 150 }}
                disabled={row.enabled !== "on"}
                onChange={(mode) =>
                  void save(row.site_uuid, { enabled: "on", mode })
                }
                options={[
                  { value: "detect", label: "检测（记录不拦截）" },
                  { value: "block", label: "拦截（命中即阻断）" },
                ]}
              />
            ),
          },
          {
            title: "操作",
            width: 90,
            render: (_, row) => (
              <Button
                size="small"
                disabled={!waf.status?.engine_installed}
                onClick={() =>
                  void save(row.site_uuid, { enabled: "on", mode: row.mode })
                }
              >
                同步
              </Button>
            ),
          },
        ]}
      />
    </div>
  );
}
