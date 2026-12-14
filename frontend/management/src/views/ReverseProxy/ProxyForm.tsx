/**
 * 网站新增/编辑表单 Modal：动态向导。
 *
 * 步骤按可用部署目标数自适应：
 *   - 多目标新增：选择服务 → 网站信息 → 高级功能 → 配置预览（4 步）
 *   - 单目标新增：目标强制绑定，网站信息 → 高级功能 → 配置预览（3 步）
 *   - 编辑态：目标锁定，网站信息 → 高级功能 → 配置预览（3 步）
 * 高级功能按所选引擎 + 站点类型动态显示（能力清单来自后端），预览锁定真实引擎。
 */
import { useEffect, useRef, useState } from "react";
import { Button, Form, Modal, Steps, message } from "antd";
import { getProxyTargets } from "@/api/proxy";
import { getUpstreamList } from "@/api/upstream";
import { UPSTREAM_DIRECT_LIMIT } from "./ProxyUpstreamBinder";
import { getCertificateOptions } from "@/api/certificate";
import type { ProxyFormData } from "@/types/manager/network/request";
import type { UpstreamItem } from "@/types/manager/network/response";
import type { ProxyItem, WebServerTarget } from "@/types/manager/network/proxy";
import type { CertificateItem } from "@/types/certificate/response";
import ProxyFormFields from "./ProxyFormFields";
import ProxyServiceStep from "./ProxyServiceStep";
import ProxyAdvancedStep from "./ProxyAdvancedStep";
import ProxyPreviewStep from "./ProxyPreviewStep";
import { buildInitialValues, buildSubmitPayload } from "./proxyFormValues";
import { MULTI_TARGET_STEPS, SINGLE_TARGET_STEPS } from "./proxySteps";
import { useProxyAdvanced } from "./useProxyAdvanced";
import { reportError } from "@/utils/error";

interface ProxyFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  record?: ProxyItem | null; /** 编辑时的网站记录（可选，新增时为 null） */
  /** 默认服务类型（nginx / caddy），作为配置预览的初始类型 */
  defaultType: string;
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (data: ProxyFormData) => Promise<void>; /** 提交回调（必填） */
}

export default function ProxyForm({
  open,
  record,
  defaultType,
  onCancel,
  onSubmit,
}: ProxyFormProps) {
  const [form] = Form.useForm<ProxyFormData>();
  const [upstreamList, setUpstreamList] = useState<UpstreamItem[]>([]);
  const [upstreamTotal, setUpstreamTotal] = useState(0);
  const [certOptions, setCertOptions] = useState<CertificateItem[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [targets, setTargets] = useState<WebServerTarget[]>([]);
  const [step, setStep] = useState(0);
  const formValuesRef = useRef<ProxyFormData | null>(null);

  const isEdit = !!record?.uuid;
  const siteType = Form.useWatch("type", form) || "reverse";
  const deployTarget = Form.useWatch("deploy_target", form);
  const sslOn = Form.useWatch("ssl_enabled", form) === "on";
  const {
    caps,
    advState,
    setAdvState,
    resetAdvanced,
    handleTargetChange,
    serialize,
  } = useProxyAdvanced({ form, open, siteType, deployTarget, sslOn });

  // HTTP 站点（反向代理/静态/子网站）才需要域名与 SSL；四层代理直接按端口监听
  const isHttpSite =
    siteType === "reverse" || siteType === "static" || siteType === "sub_site";
  const needUpstream = siteType === "reverse" || siteType === "sub_site";
  // 多目标新增才需要服务选择步；单目标强制绑定、编辑态锁定
  const multiTarget = !isEdit && targets.length > 1;
  const infoStep = multiTarget ? 1 : 0;
  const advancedStep = infoStep + 1;
  const previewStep = advancedStep + 1;

  useEffect(() => {
    if (open) {
      // 部署目标列表（新增时选择写盘服务；失败时表单内下拉为空并提示）
      getProxyTargets()
        .then((list) => {
          const installed = list.filter((t) => t.installed);
          setTargets(installed);
          // 仅一个可用目标：强制绑定，跳过服务选择步
          if (!record?.uuid && installed.length === 1) {
            form.setFieldValue("deploy_target", installed[0].key);
          }
        })
        .catch(() => setTargets([]));
      getUpstreamList({ page: 1, size: UPSTREAM_DIRECT_LIMIT })
        .then((res) => {
          setUpstreamList(res.items || []);
          setUpstreamTotal(res.total || 0);
        })
        .catch((e) => message.error(reportError(e, "加载上游列表")));
      getCertificateOptions()
        .then((res) => setCertOptions(res.list || []))
        .catch(() => setCertOptions([]));
      form.setFieldsValue(buildInitialValues(record));
      resetAdvanced(record?.advanced_config);
      setStep(0);
      formValuesRef.current = null;
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 仅打开弹窗时重置，resetAdvanced 稳定
  }, [open, record, form]);

  // 切换类型时清空不相关字段，避免残留脏数据
  useEffect(() => {
    if (!open) return;
    const next: Partial<ProxyFormData> = {};
    if (siteType === "tcp_udp") {
      next.domain = "";
      next.path = "/";
      next.protocol = "http";
      next.ssl_enabled = "off";
      next.ssl_auto = "off";
      next.ssl_cert_uuid = undefined;
      next.upstream_uuid = undefined;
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
      next.upstream_uuid = undefined;
    }
    form.setFieldsValue(next);
  }, [siteType, open, form]);

  // 协议不再是独立选项：HTTP 站点统一由 SSL 开关决定 http / https，
  // 避免“协议 HTTPS”和“启用 SSL”两套语义并存。
  useEffect(() => {
    if (!open || !isHttpSite) return;
    form.setFieldValue("protocol", sslOn ? "https" : "http");
  }, [open, isHttpSite, sslOn, form]);

  /** 服务选择步 → 网站信息步：只校验公共字段 */
  const goServiceNext = async () => {
    try {
      await form.validateFields(["deploy_target", "name", "type"]);
      setStep(infoStep);
    } catch {
      // 校验失败停留在服务选择步
    }
  };

  /** 网站信息步 → 高级功能步：校验本步字段（含 SSL 证书必选） */
  const goInfoNext = async () => {
    try {
      await form.validateFields();
      setStep(advancedStep);
    } catch {
      // 校验失败停留在网站信息步
    }
  };

  /** 高级功能步 → 配置预览：全量校验并序列化高级配置 */
  const goAdvancedNext = async () => {
    try {
      const values = await form.validateFields();
      // 协议字段已从表单移除，按 SSL 开关显式派生，避免 payload 缺少
      // protocol 时数据库回落到 http，与启用 SSL 的站点不一致。
      const protocol = isHttpSite
        ? sslOn
          ? "https"
          : "http"
        : form.getFieldValue("protocol");
      formValuesRef.current = {
        ...values,
        protocol,
        advanced_config: serialize(),
      };
      setStep(previewStep);
    } catch {
      // 校验失败停留在高级功能步
    }
  };

  const handleSubmit = async () => {
    if (!formValuesRef.current) return;
    setSubmitting(true);
    try {
      await onSubmit(buildSubmitPayload(formValuesRef.current));
    } finally {
      setSubmitting(false);
    }
  };

  /** 向导下一步：服务选择 → 网站信息 → 高级功能 → 配置预览 */
  const handleNext = () => {
    if (multiTarget && step === 0) {
      void goServiceNext();
      return;
    }
    if (step === infoStep) {
      void goInfoNext();
      return;
    }
    void goAdvancedNext();
  };

  const previousStep =
    step === previewStep ? advancedStep : step === advancedStep ? infoStep : 0;

  const stepItems = multiTarget ? MULTI_TARGET_STEPS : SINGLE_TARGET_STEPS;

  return (
    <Modal
      title={isEdit ? "编辑网站" : "新增网站"}
      open={open}
      onCancel={onCancel}
      destroyOnHidden
      width={720}
      footer={
        <div style={{ display: "flex", justifyContent: "flex-end" }}>
          {step > 0 && (
            <Button
              onClick={() => setStep(previousStep)}
              style={{ marginRight: 8 }}
            >
              上一步
            </Button>
          )}
          <Button onClick={onCancel} style={{ marginRight: 8 }}>
            取消
          </Button>
          {step === previewStep ? (
            <Button type="primary" loading={submitting} onClick={handleSubmit}>
              提交
            </Button>
          ) : (
            <Button type="primary" onClick={handleNext}>
              下一步
            </Button>
          )}
        </div>
      }
    >
      <Steps
        current={step}
        size="small"
        items={stepItems}
        style={{ marginBottom: 24 }}
      />
      <Form form={form} layout="vertical">
        {multiTarget && (
          <div style={{ display: step === 0 ? "block" : "none" }}>
            <ProxyServiceStep
              targets={targets}
              onTargetChange={handleTargetChange}
            />
          </div>
        )}
        <div style={{ display: step === infoStep ? "block" : "none" }}>
          <ProxyFormFields
            form={form}
            upstreamList={upstreamList}
            upstreamTotal={upstreamTotal}
            certOptions={certOptions}
            siteType={siteType}
            isHttpSite={isHttpSite}
            needUpstream={needUpstream}
            targets={targets}
            isEdit={isEdit}
            showCommon={!multiTarget}
          />
        </div>
        <div style={{ display: step === advancedStep ? "block" : "none" }}>
          <ProxyAdvancedStep
            capabilities={caps.capabilities}
            engine={caps.engine}
            siteType={siteType}
            sslEnabled={sslOn}
            advanced={advState}
            onAdvancedChange={setAdvState}
            deployTarget={deployTarget || ""}
          />
        </div>
      </Form>
      {step === previewStep && (
        <ProxyPreviewStep
          formValuesRef={formValuesRef}
          defaultType={defaultType}
        />
      )}
    </Modal>
  );
}
