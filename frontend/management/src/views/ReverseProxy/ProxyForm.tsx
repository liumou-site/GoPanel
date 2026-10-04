/** 网站新增/编辑表单 Modal：两步向导（信息填写 → 配置预览，预览步骤才提交） */
import { useEffect, useRef, useState } from "react";
import { Button, Form, Modal, Steps, message } from "antd";
import { getProxyTargets } from "@/api/proxy";
import { getUpstreamAll } from "@/api/upstream";
import { getDNSList } from "@/api/dns";
import type { DNSRecord } from "@/types/dns/response";
import { getCertificateOptions } from "@/api/certificate";
import type {
  ProxyBindItem,
  ProxyFormData,
} from "@/types/manager/network/request";
import type { UpstreamItem } from "@/types/manager/network/response";
import type { ProxyItem, WebServerTarget } from "@/types/manager/network/proxy";
import type { CertificateItem } from "@/types/certificate/response";
import type { BindRow } from "./ProxyUpstreamBinder";
import ProxyFormFields from "./ProxyFormFields";
import ProxyPreviewStep from "./ProxyPreviewStep";
import { reportError } from "@/utils/error";

interface ProxyFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  record?: ProxyItem | null; /** 编辑时的网站记录（可选，新增时为 null） */
  initialBinds?: ProxyBindItem[]; /** 编辑时已绑定的上游列表（可选） */
  /** 默认服务类型（nginx / caddy），作为配置预览的初始类型 */
  defaultType: string;
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (
    data: ProxyFormData,
    binds: ProxyBindItem[],
  ) => Promise<void>; /** 提交回调（必填） */
}

export default function ProxyForm({
  open,
  record,
  initialBinds,
  defaultType,
  onCancel,
  onSubmit,
}: ProxyFormProps) {
  const [form] = Form.useForm<ProxyFormData>();
  const [upstreamList, setUpstreamList] = useState<UpstreamItem[]>([]);
  const [dnsOptions, setDnsOptions] = useState<string[]>([]);
  const [certOptions, setCertOptions] = useState<CertificateItem[]>([]);
  const [bindRows, setBindRows] = useState<BindRow[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [targets, setTargets] = useState<WebServerTarget[]>([]);
  // 向导：0 = 信息填写，1 = 配置预览
  const [step, setStep] = useState(0);
  const formValuesRef = useRef<ProxyFormData | null>(null);
  const bindsRef = useRef<ProxyBindItem[]>([]);
  const isEdit = !!record?.uuid;
  const siteType = Form.useWatch("type", form) || "reverse";

  // HTTP 站点（反向代理/静态/子网站）才需要域名与 SSL；四层代理直接按端口监听
  const isHttpSite =
    siteType === "reverse" || siteType === "static" || siteType === "sub_site";
  // 需要绑定上游的站点（静态网站为文件托管，不绑定）
  const needUpstream = siteType === "reverse" || siteType === "sub_site";

  useEffect(() => {
    if (open) {
      // 部署目标列表（新增时选择写盘服务；失败时表单内下拉为空并提示）
      getProxyTargets()
        .then((list) => setTargets(list.filter((t) => t.installed)))
        .catch(() => setTargets([]));
      getUpstreamAll()
        .then((list) => setUpstreamList(list || []))
        .catch((e) => message.error(reportError(e, "加载上游列表")));
      // 联动 dns-go：拉取解析记录供域名快速选择
      getDNSList({ page: 1, page_size: 100 })
        .then((res) =>
          setDnsOptions((res.list || []).map((r: DNSRecord) => r.full_domain)),
        )
        .catch(() => setDnsOptions([]));
      // 托管证书列表：站点可直接引用，避免手工粘贴 PEM
      getCertificateOptions()
        .then((res) => setCertOptions(res.list || []))
        .catch(() => setCertOptions([]));
      form.setFieldsValue({
        name: record?.name || "",
        type: record?.type || "reverse",
        listen_port: record?.listen_port || 8080,
        domain: record?.domain || "",
        path: record?.path || "/",
        protocol: record?.protocol || "http",
        load_balance: record?.load_balance || "round_robin",
        ssl_enabled: record?.ssl_enabled || "off",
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
      });
      // 回到向导第一步并清空预览（仅打开弹窗时重置，不受上游列表加载影响）
      setStep(0);
      formValuesRef.current = null;
      bindsRef.current = [];
    }
  }, [open, record, form, defaultType]);

  // 编辑态上游绑定回填：上游列表就绪后映射一次，不重置向导步骤
  useEffect(() => {
    if (!open || !initialBinds || initialBinds.length === 0) {
      setBindRows([]);
      return;
    }
    setBindRows(
      initialBinds.map((b) => {
        const up = upstreamList.find((u) => u.uuid === b.upstream_uuid);
        return { ...b, name: up?.name, dial: up?.dial };
      }),
    );
  }, [open, initialBinds, upstreamList]);

  // 切换类型时清空不相关字段，避免残留脏数据
  useEffect(() => {
    if (!open) return;
    const next: Partial<ProxyFormData> = {};
    if (siteType === "tcp_udp") {
      next.domain = "";
      next.path = "/";
      next.protocol = "http";
      next.ssl_enabled = "off";
      next.ssl_cert_uuid = undefined;
      setBindRows([]);
    }
    if (siteType !== "static") {
      next.site_dir = "";
      next.index_files = "";
    }
    if (siteType !== "tcp_udp") {
      next.proxy_protocol = "tcp";
      next.proxy_target = "";
    }
    if (siteType === "static") {
      next.load_balance = "round_robin";
      setBindRows([]);
    }
    form.setFieldsValue(next);
  }, [siteType, open, form]);

  const buildBinds = (): ProxyBindItem[] =>
    needUpstream
      ? bindRows.map((r) => ({
          upstream_uuid: r.upstream_uuid,
          weight: r.weight,
          backup: r.backup,
        }))
      : [];

  /** 第一步 → 第二步：校验通过后保存表单值并加载配置预览 */
  const goPreview = async () => {
    try {
      const values = await form.validateFields();
      formValuesRef.current = values;
      bindsRef.current = buildBinds();
      setStep(1);
    } catch {
      // 校验失败停留在信息步骤
    }
  };

  const handleSubmit = async () => {
    if (!formValuesRef.current) return;
    setSubmitting(true);
    try {
      const { auth_users, ...rest } = formValuesRef.current;
      // 授权用户行数组原样上传（后端负责加密与「留空保持原密码」合并）
      const payload: ProxyFormData = {
        ...rest,
        auth_users: (auth_users || []).map((u) => ({
          username: u.username,
          password: u.password || "",
        })),
      } as ProxyFormData;
      await onSubmit(payload, bindsRef.current);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={isEdit ? "编辑网站" : "新增网站"}
      open={open}
      onCancel={onCancel}
      destroyOnClose
      width={720}
      footer={
        step === 0 ? (
          <div style={{ display: "flex", justifyContent: "flex-end" }}>
            <Button onClick={onCancel} style={{ marginRight: 8 }}>
              取消
            </Button>
            <Button type="primary" onClick={goPreview}>
              下一步
            </Button>
          </div>
        ) : (
          <div style={{ display: "flex", justifyContent: "flex-end" }}>
            <Button onClick={() => setStep(0)} style={{ marginRight: 8 }}>
              上一步
            </Button>
            <Button onClick={onCancel} style={{ marginRight: 8 }}>
              取消
            </Button>
            <Button type="primary" loading={submitting} onClick={handleSubmit}>
              提交
            </Button>
          </div>
        )
      }
    >
      <Steps
        current={step}
        size="small"
        items={[{ title: "网站信息" }, { title: "配置预览" }]}
        style={{ marginBottom: 24 }}
      />
      <div style={{ display: step === 0 ? "block" : "none" }}>
        <ProxyFormFields
          form={form}
          upstreamList={upstreamList}
          dnsOptions={dnsOptions}
          certOptions={certOptions}
          bindRows={bindRows}
          setBindRows={setBindRows}
          siteType={siteType}
          isHttpSite={isHttpSite}
          needUpstream={needUpstream}
          targets={targets}
          isEdit={isEdit}
        />
      </div>
      {step === 1 && (
        <ProxyPreviewStep
          formValuesRef={formValuesRef}
          bindsRef={bindsRef}
          defaultType={defaultType}
        />
      )}
    </Modal>
  );
}
