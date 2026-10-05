/** 绑定域名字段（自 ProxyFormFields 拆分）：输入框保留自定义填写，级联从 DNS 记录选择 */

import { useEffect, useState } from "react";
import { AutoComplete, Cascader, Form, message } from "antd";
import type { CascaderProps, FormInstance } from "antd";
import { getDNSList, getDNSRecordDomains, getDNSSources } from "@/api/dns";
import type { DNSRecordItem, DNSRecordSource } from "@/types/dns/response";
import type { ProxyFormData } from "@/types/manager/network/request";
import { reportError } from "@/utils/error";

/** 级联选项（在 antd 选项上借索引签名补充寻址字段：源类型 / 账号 UUID / 所在域名） */
type PickerOption = NonNullable<CascaderProps["options"]>[number];

interface ProxyDomainFieldProps {
  form: FormInstance<ProxyFormData>; /** 父组件传入的表单实例（必填） */
}

/** 完整域名：dns-go 源用 full_domain；云账号源由 host（@ 为根）拼回 */
function fullDomainOf(r: DNSRecordItem): string {
  if (r.full_domain) return r.full_domain;
  if (!r.domain) return "";
  return r.host && r.host !== "@" ? `${r.host}.${r.domain}` : r.domain;
}

/** 超长记录值截断，避免级联菜单过宽 */
function shorten(s: string, n = 24): string {
  return s.length > n ? `${s.slice(0, n)}…` : s;
}

/** 可用于网站绑定的记录类型：地址与别名记录；MX/TXT/NS 等不能作站点域名 */
const WEB_RECORD_TYPES = new Set(["A", "AAAA", "CNAME"]);

const isWebRecord = (r: DNSRecordItem): boolean =>
  WEB_RECORD_TYPES.has((r.type || "").toUpperCase());

/** 级联空态占位（disabled，仅提示不可选；区分「无记录」与「有记录但类型不可用」） */
function emptyLeaf(records: DNSRecordItem[]): PickerOption[] {
  if (records.length === 0) {
    return [
      {
        value: "__empty__",
        label: "（暂无解析记录）",
        disabled: true,
        isLeaf: true,
      },
    ];
  }
  return [
    {
      value: "__empty__",
      label: "（无 A/AAAA/CNAME 可用记录）",
      disabled: true,
      isLeaf: true,
    },
  ];
}

export default function ProxyDomainField({ form }: ProxyDomainFieldProps) {
  // 输入框快捷补全：dns-go 记录的完整域名
  const [dnsOptions, setDnsOptions] = useState<string[]>([]);
  // 级联选项：数据源（dns-go / 云账号）→ 域名 → 解析记录；为空时隐藏选择器
  const [options, setOptions] = useState<PickerOption[]>([]);

  useEffect(() => {
    let alive = true;
    getDNSSources()
      .then(async (res) => {
        const ok = (res.list || []).filter((s) => s.ok);
        if (!alive) return;
        // 先铺数据源层级（账号源展开时经 loadData 拉取）
        setOptions(buildSourceOptions(ok));
        const dnsgo = ok.find((s) => s.kind === "dnsgo");
        if (!dnsgo) return;
        // dns-go 记录一次拉取：既做输入框快捷项，也预铺级联第二级
        const records = await getDNSList({
          source: "dnsgo",
          page: 1,
          page_size: 100,
        })
          .then((r) => r.list || [])
          .catch(() => [] as DNSRecordItem[]);
        if (!alive) return;
        const quick: string[] = [];
        const leaves: PickerOption[] = [];
        const seen = new Set<string>();
        for (const r of records) {
          if (!isWebRecord(r)) continue;
          const full = fullDomainOf(r);
          if (!full || seen.has(full)) continue;
          seen.add(full);
          quick.push(full);
          leaves.push({
            value: full,
            label: `${full}（${r.type} → ${shorten(r.value)}）`,
            isLeaf: true,
          });
        }
        setDnsOptions(quick);
        setOptions(
          buildSourceOptions(ok).map((o) =>
            o.kind === "dnsgo"
              ? { ...o, children: leaves.length ? leaves : emptyLeaf(records) }
              : o,
          ),
        );
      })
      .catch(() => {
        // 数据源不可用：隐藏选择器，仅保留手动输入
        if (alive) setOptions([]);
      });
    return () => {
      alive = false;
    };
  }, []);

  /** 级联懒加载：账号源展开拉云厂商域名，域名展开拉该域名下的解析记录 */
  const loadData: NonNullable<CascaderProps["loadData"]> = async (
    selectedOptions,
  ) => {
    const root = selectedOptions[0];
    const node = selectedOptions[selectedOptions.length - 1];
    if (!root || !node || (node.children && node.children.length > 0)) return;
    try {
      if (root.kind === "account" && node.isSource) {
        const res = await getDNSRecordDomains(String(root.accountId));
        const domains = res.domains || [];
        node.children = domains.length
          ? domains.map((z) => ({
              value: z,
              label: z,
              isLeaf: false,
              accountId: root.accountId,
              zone: z,
            }))
          : [
              {
                value: "__empty__",
                label: "（该账号下无域名）",
                disabled: true,
                isLeaf: true,
              },
            ];
      } else if (node.zone && node.accountId) {
        const res = await getDNSList({
          source: "account",
          account: String(node.accountId),
          domain: String(node.zone),
          page: 1,
          page_size: 100,
        });
        const records = res.list || [];
        const usable = records.filter(isWebRecord);
        node.children = usable.length
          ? usable.map((r) => ({
              value: fullDomainOf(r) || String(node.zone),
              label: `${r.host === "@" ? "@（根域名）" : r.host}（${r.type} → ${shorten(r.value)}）`,
              isLeaf: true,
            }))
          : emptyLeaf(records);
      } else {
        return;
      }
      setOptions((prev) => [...prev]);
    } catch (e) {
      // 不落占位子节点：收起后再展开可重试
      message.error(reportError(e, "加载 DNS 数据"));
    }
  };

  /** 选中叶子记录即回填域名输入框；数据源层级选中不动作 */
  const onCascaderChange: NonNullable<CascaderProps["onChange"]> = (
    _value,
    selectedOptions,
  ) => {
    const last = selectedOptions?.[selectedOptions.length - 1];
    if (!last || last.disabled || last.isSource) return;
    const domain = String(last.value ?? "");
    if (domain && !domain.startsWith("__")) form.setFieldsValue({ domain });
  };

  return (
    <Form.Item
      label="绑定域名（可从 DNS 记录选择或自定义填写）"
      style={{ flex: 1 }}
      tooltip="可自定义输入，多个域名用英文逗号分隔；也可点右侧「从 DNS 记录选择」按 数据源 → 域名 → 记录 级联选取（支持 dns-go 联动与云账号），仅列出可用于网站绑定的记录类型（A/AAAA/CNAME）"
    >
      <div style={{ display: "flex", gap: 8 }}>
        <Form.Item name="domain" noStyle>
          <AutoComplete
            style={{ flex: 1 }}
            placeholder="如：example.com，可自定义输入"
            options={dnsOptions.map((d) => ({ value: d }))}
            filterOption={(input, option) =>
              (option?.value ?? "").toLowerCase().includes(input.toLowerCase())
            }
          />
        </Form.Item>
        {options.length > 0 && (
          <Cascader
            style={{ width: 160 }}
            options={options}
            loadData={loadData}
            onChange={onCascaderChange}
            allowClear={false}
            placeholder="从 DNS 记录选择"
          />
        )}
      </div>
    </Form.Item>
  );
}

/** 顶级数据源节点：dns-go 单源直达记录；账号源展开后再拉域名列表 */
function buildSourceOptions(sources: DNSRecordSource[]): PickerOption[] {
  return sources.map((s) => ({
    value: `${s.kind}:${s.id}`,
    label: s.kind === "dnsgo" ? "dns-go 联动" : `${s.name}（${s.provider}）`,
    isSource: true,
    isLeaf: false,
    kind: s.kind,
    accountId: s.id,
  }));
}
