/** 网站信息填写表单（自 ProxyForm.tsx 拆分）：按网站类型条件渲染 */
import { Form, Input, InputNumber, Radio, Select, Switch } from "antd";
import type { FormInstance } from "antd";
import type { ProxyFormData } from "@/types/manager/network/request";
import type { UpstreamItem } from "@/types/manager/network/response";
import type { WebServerTarget } from "@/types/manager/network/proxy";
import type { CertificateItem } from "@/types/certificate/response";
import ProxyDomainField from "./ProxyDomainField";
import SiteTypeHelp from "@/views/ReverseProxy/SiteTypeHelp";
import ProxyUpstreamBinder from "./ProxyUpstreamBinder";
import ProxyAuthFields from "./ProxyAuthFields";
import { webServerTargetLabel } from "./ServerMeta";

/** 网站类型选项 */
const TYPE_OPTIONS = [
  { value: "reverse", label: "反向代理" },
  { value: "static", label: "静态网站" },
  { value: "sub_site", label: "子网站" },
  { value: "tcp_udp", label: "TCP/UDP 代理" },
];

/** SSL 开关：后端 ssl_enabled 是 on/off 字符串，Switch 不能直接当 boolean 用 */
function SSLEnabledSwitch({
  value,
  onChange,
}: {
  value?: string;
  onChange?: (value: string) => void;
}) {
  return (
    <Switch
      checkedChildren="开启"
      unCheckedChildren="关闭"
      checked={value === "on"}
      onChange={(checked) => onChange?.(checked ? "on" : "off")}
    />
  );
}

/**
 * 部署服务的可用性提示：后端在提交前会拦下「服务没跑 / 配置目录不可写」
 * （见 internal/service/proxy/site_target_check.go），但站点表单里同时刻能选出
 * 多个目标，「哪个不能用」得当场说清 —— 否则用户填完整个表单才在提交时被拦，
 * 又得回来重选。
 */
function targetWarning(targets: WebServerTarget[]): string | undefined {
  const bad = targets.filter((t) => !t.running || !t.writable);
  if (bad.length === 0) return undefined;
  const names = Array.from(new Set(bad.map((t) => t.display_name))).join("、");
  return `${names} 当前不可用（未运行或配置目录不可写），选中后会被拦截，请先启动服务`;
}

/** 部署服务下拉的补充说明：编辑态沿用原目标，其余场景提示会即时写盘生效 */
function targetExtra(
  targets: WebServerTarget[],
  isEdit: boolean,
): string | undefined {
  if (isEdit) return "编辑时沿用原部署目标";
  if (targets.length === 0) {
    return "本机没有已安装的 Web 服务，请先安装 nginx / openresty / caddy";
  }
  return undefined;
}

interface ProxyFormFieldsProps {
  form: FormInstance<ProxyFormData>; /** 父组件传入的表单实例（必填） */
  upstreamList: UpstreamItem[]; /** 已加载的上游（首页，必填） */
  upstreamTotal: number; /** 上游总数（绑定选择器按它决定下拉还是弹窗搜索，必填） */
  certOptions: CertificateItem[]; /** 可选证书列表（必填） */
  siteType: string; /** 当前选中的网站类型（必填） */
  isHttpSite: boolean; /** 是否为 HTTP 类站点（必填） */
  needUpstream: boolean; /** 是否需要绑定上游（必填） */
  targets: WebServerTarget[]; /** 已安装的部署目标服务列表（必填） */
  isEdit: boolean; /** 是否编辑态（编辑时部署目标锁定沿用原值） */
}

export default function ProxyFormFields({
  form,
  upstreamList,
  upstreamTotal,
  certOptions,
  siteType,
  isHttpSite,
  needUpstream,
  targets,
  isEdit,
}: ProxyFormFieldsProps) {
  const sslEnabled = Form.useWatch("ssl_enabled", form) === "on";
  return (
    <Form form={form} layout="vertical">
      <Form.Item
        label="网站类型"
        name="type"
        rules={[{ required: true, message: "请选择网站类型" }]}
        tooltip={{
          title: <SiteTypeHelp />,
          placement: "leftTop",
        }}
      >
        <Radio.Group options={TYPE_OPTIONS} optionType="button" />
      </Form.Item>
      <Form.Item
        label="部署服务"
        name="deploy_target"
        rules={[{ required: true, message: "请选择部署目标服务" }]}
        tooltip={
          isEdit
            ? "编辑时不修改部署目标（站点配置写盘位置保持不变）"
            : "站点配置将立即写入该服务并重载生效"
        }
        extra={targetExtra(targets, isEdit)}
        validateStatus={targetWarning(targets) ? "warning" : undefined}
        help={targetWarning(targets)}
      >
        <Select
          placeholder="选择配置写入的目标 Web 服务"
          disabled={isEdit}
          options={targets.map((t) => ({
            value: t.key,
            label: `${webServerTargetLabel(t)}${t.running && t.writable ? "" : "（不可用）"}`,
          }))}
        />
      </Form.Item>
      <Form.Item
        label="网站名称"
        name="name"
        rules={[{ required: true, message: "请输入网站名称" }]}
      >
        <Input placeholder="如：my-web" />
      </Form.Item>
      {siteType === "static" && (
        <Form.Item
          label="站点根目录"
          name="site_dir"
          rules={[{ required: true, message: "请输入站点根目录" }]}
          tooltip="静态文件所在目录，如 /www/wwwroot/my-web"
        >
          <Input placeholder="如：/www/wwwroot/my-web" />
        </Form.Item>
      )}
      {isHttpSite && (
        <div style={{ display: "flex", gap: 16 }}>
          <Form.Item
            label="监听端口"
            name="listen_port"
            rules={[{ required: true, message: "请输入监听端口" }]}
            style={{ flex: 1 }}
          >
            <InputNumber min={1} max={65535} style={{ width: "100%" }} />
          </Form.Item>
          <ProxyDomainField form={form} />
        </div>
      )}
      {siteType === "tcp_udp" && (
        <div style={{ display: "flex", gap: 16 }}>
          <Form.Item
            label="监听端口"
            name="listen_port"
            rules={[{ required: true, message: "请输入监听端口" }]}
            style={{ flex: 1 }}
          >
            <InputNumber min={1} max={65535} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            label="四层协议"
            name="proxy_protocol"
            rules={[{ required: true, message: "请选择协议" }]}
            style={{ flex: 1 }}
          >
            <Select
              options={[
                { value: "tcp", label: "TCP" },
                { value: "udp", label: "UDP" },
              ]}
            />
          </Form.Item>
          <Form.Item
            label="转发目标"
            name="proxy_target"
            rules={[{ required: true, message: "请输入转发目标" }]}
            tooltip="如 127.0.0.1:3306"
            style={{ flex: 1 }}
          >
            <Input placeholder="host:port" />
          </Form.Item>
        </div>
      )}
      {(siteType === "reverse" || siteType === "sub_site") && (
        <div style={{ display: "flex", gap: 16 }}>
          <Form.Item
            label={siteType === "sub_site" ? "子路径" : "路径前缀"}
            name="path"
            style={{ flex: 1 }}
            rules={
              siteType === "sub_site"
                ? [{ required: true, message: "子网站必须填写子路径" }]
                : undefined
            }
          >
            <Input
              placeholder={siteType === "sub_site" ? "如 /blog" : "默认 /"}
            />
          </Form.Item>
          <Form.Item label="协议" name="protocol" style={{ flex: 1 }}>
            <Select
              options={[
                { value: "http", label: "HTTP" },
                { value: "https", label: "HTTPS" },
              ]}
            />
          </Form.Item>
          <Form.Item label="负载均衡" name="load_balance" style={{ flex: 1 }}>
            <Select
              options={[
                { value: "round_robin", label: "轮询" },
                { value: "ip_hash", label: "IP哈希" },
                { value: "least_conn", label: "最少连接" },
              ]}
            />
          </Form.Item>
        </div>
      )}
      {siteType === "static" && (
        <Form.Item label="默认文档" name="index_files">
          <Input placeholder="index.html,index.htm（逗号分隔）" />
        </Form.Item>
      )}
      {isHttpSite && (
        <>
          <Form.Item label="启用 SSL" name="ssl_enabled">
            <SSLEnabledSwitch />
          </Form.Item>
          {sslEnabled && (
            <Form.Item
              label="引用托管证书"
              name="ssl_cert_uuid"
              tooltip="在「SSL 证书」页签发自签证书后在此引用；不引用时 Caddy 使用内置 CA 自签（浏览器会提示不受信任）"
            >
              <Select
                allowClear
                placeholder="不引用（使用 Caddy 内置自签）"
                options={certOptions.map((c) => ({
                  value: c.uuid,
                  label: `${c.name}（${(c.domains || []).join(", ")}）${
                    c.expired ? " · 已过期" : ""
                  }`,
                }))}
              />
            </Form.Item>
          )}
        </>
      )}
      <Form.Item
        label="高级配置"
        name="extra_config"
        tooltip="逐行追加进站点块内：可写 nginx 指令、Caddy 指令或 OpenResty Lua（如 WebSocket 头、缓存、限流、content_by_lua_block 等），保存后随站点配置一起下发"
      >
        <Input.TextArea
          rows={6}
          className="ssh-mono"
          placeholder={
            '# 例：WebSocket 支持（nginx 系）\nproxy_set_header Upgrade $http_upgrade;\nproxy_set_header Connection "upgrade";\n\n# 例：OpenResty Lua\n# header_filter_by_lua_block { ngx.header["X-Powered"] = "gopanel" }'
          }
        />
      </Form.Item>
      {siteType !== "tcp_udp" && <ProxyAuthFields form={form} />}
      <Form.Item label="状态" name="status">
        <Select
          options={[
            { value: "enabled", label: "启用" },
            { value: "disabled", label: "禁用" },
          ]}
        />
      </Form.Item>
      <Form.Item label="备注" name="remark">
        <Input.TextArea rows={2} placeholder="可选备注" />
      </Form.Item>
      {needUpstream && (
        <Form.Item
          label="上游绑定"
          name="upstream_uuid"
          preserve={false}
          tooltip="一个网站只绑定一个上游组（与 nginx proxy_pass 单目标语义一致）；多后端节点与权重在「上游管理」的组内节点绑定中配置"
        >
          <ProxyUpstreamBinder
            upstreamList={upstreamList}
            total={upstreamTotal}
          />
        </Form.Item>
      )}
    </Form>
  );
}
