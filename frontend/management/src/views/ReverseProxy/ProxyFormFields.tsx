/**
 * 网站信息填写表单（自 ProxyForm.tsx 拆分）：按网站类型条件渲染。
 *
 * 多目标创建时公共信息（类型/名称/服务）在第 1 步 ProxyServiceStep 填写，
 * 本组件 showCommon=false 只渲染类型专属配置；单目标/编辑态 showCommon=true
 * 一并渲染公共信息与只读的部署服务展示（目标强制绑定/锁定）。
 * Form 外壳由父组件 ProxyForm 提供，本组件只渲染 Form.Item。
 */
import { Form, Input, InputNumber, Select, Space, Typography } from "antd";
import type { FormInstance } from "antd";
import type { ProxyFormData } from "@/types/manager/network/request";
import type { UpstreamItem } from "@/types/manager/network/response";
import type { WebServerTarget } from "@/types/manager/network/proxy";
import type { CertificateItem } from "@/types/certificate/response";
import ProxyDomainField from "./ProxyDomainField";
import ProxyCommonFields from "./ProxyCommonFields";
import ProxyUpstreamBinder from "./ProxyUpstreamBinder";
import ProxyAuthFields from "./ProxyAuthFields";
import ProxySslFields from "./ProxySslFields";
import {
  DeployTargetTag,
  parseDeployTarget,
  targetExtra,
  targetWarning,
} from "./ServerMeta";

/** 部署服务只读展示（单目标强制绑定 / 编辑态锁定；值由 Form.Item 注入） */
function TargetDisplay({ value }: { value?: string }) {
  return (
    <Space size={8}>
      <DeployTargetTag target={value || ""} />
      {!value && (
        <Typography.Text type="secondary">暂无可用服务</Typography.Text>
      )}
    </Space>
  );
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
  showCommon: boolean; /** 是否渲染公共信息（类型/名称/部署服务展示） */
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
  showCommon,
}: ProxyFormFieldsProps) {
  const deployTarget = Form.useWatch("deploy_target", form);
  const targetIsCaddy = parseDeployTarget(deployTarget || "").kind === "caddy";
  const targetWarningText = targetWarning(targets, deployTarget);

  return (
    <>
      {showCommon && (
        <>
          <ProxyCommonFields />
          <Form.Item
            label="部署服务"
            name="deploy_target"
            rules={[
              {
                required: true,
                message: "暂无可用部署服务，请先安装 nginx / openresty / caddy",
              },
            ]}
            extra={targetExtra(targets, isEdit)}
            validateStatus={targetWarningText ? "warning" : undefined}
            help={targetWarningText}
          >
            <TargetDisplay />
          </Form.Item>
        </>
      )}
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
        </div>
      )}
      {siteType === "static" && (
        <Form.Item label="默认文档" name="index_files">
          <Input placeholder="index.html,index.htm（逗号分隔）" />
        </Form.Item>
      )}
      {isHttpSite && (
        <ProxySslFields
          form={form}
          certOptions={certOptions}
          targetIsCaddy={targetIsCaddy}
        />
      )}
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
          label="上游组"
          name="upstream_uuid"
          preserve={false}
          rules={[
            {
              required: true,
              message:
                "反向代理必须选择一个上游组；请先到「上游管理」创建上游并绑定后端节点",
            },
          ]}
          tooltip="网站只选择上游组；后端节点、权重与负载均衡策略统一在上游组内管理"
          extra="未选择上游组时无法保存：后端节点与负载均衡策略都在上游组内配置"
        >
          <ProxyUpstreamBinder
            upstreamList={upstreamList}
            total={upstreamTotal}
          />
        </Form.Item>
      )}
    </>
  );
}
