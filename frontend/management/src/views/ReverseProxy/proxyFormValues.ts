/** 网站表单初始值（编辑回填 / 新增默认），自 ProxyForm.tsx 拆分 */
import type { ProxyFormData } from "@/types/manager/network/request";
import type { ProxyItem } from "@/types/manager/network/proxy";

/** 打开表单时的初始值：编辑态回填记录，新增态给默认 */
export function buildInitialValues(record?: ProxyItem | null): ProxyFormData {
  return {
    name: record?.name || "",
    type: record?.type || "reverse",
    listen_port: record?.listen_port || 8080,
    domain: record?.domain || "",
    path: record?.path || "/",
    protocol: record?.protocol || "http",
    load_balance: record?.load_balance || "round_robin",
    upstream_uuid: record?.upstream_uuid || undefined,
    ssl_enabled: record?.ssl_enabled || "off",
    ssl_auto: record?.ssl_auto || "off",
    ssl_cert_uuid: record?.ssl_cert_uuid || undefined,
    status: record?.status || "enabled",
    remark: record?.remark || "",
    extra_config: record?.extra_config || "",
    auth_enabled: record?.auth_enabled || "off",
    auth_realm: record?.auth_realm || "",
    auth_users: (record?.auth_user_names || []).map((u) => ({
      username: u,
      password: "",
    })),
    site_dir: record?.site_dir || "",
    index_files: record?.index_files || "index.html,index.htm",
    proxy_protocol: record?.proxy_protocol || "tcp",
    proxy_target: record?.proxy_target || "",
    parent_uuid: record?.parent_uuid || undefined,
    deploy_target: record?.deploy_target || undefined,
  };
}
