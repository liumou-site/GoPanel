/**
 * 多目标创建的第 1 步：选择部署服务 + 公共信息（类型 / 名称）。
 *
 * 仅一个可用目标或编辑态不走本步（目标强制绑定 / 锁定，见 ProxyForm）。
 * 服务切换可能清除不被新引擎支持的高级配置，确认逻辑由父组件的
 * onTargetChange 承担：commit 为 Form.Item 注入的写值回调，确认后才调用。
 */
import { Form, Select } from "antd";
import type { WebServerTarget } from "@/types/manager/network/proxy";
import ProxyCommonFields from "./ProxyCommonFields";
import { targetExtra, targetWarning, webServerTargetLabel } from "./ServerMeta";

/** 部署服务下拉（受控于 Form.Item；选中先经 onPick 确认再写值） */
function TargetSelect({
  value,
  onChange,
  targets,
  onPick,
}: {
  value?: string;
  onChange?: (key: string) => void;
  targets: WebServerTarget[];
  onPick: (key: string, commit: (key: string) => void) => void;
}) {
  return (
    <Select
      placeholder="选择配置写入的目标 Web 服务"
      value={value}
      onChange={(key) => onPick(key, (k) => onChange?.(k))}
      options={targets.map((t) => ({
        value: t.key,
        label: `${webServerTargetLabel(t)}${t.running && t.writable ? "" : "（不可用）"}`,
      }))}
    />
  );
}

interface ProxyServiceStepProps {
  targets: WebServerTarget[]; /** 已安装的部署目标（必填） */
  /** 服务选中回调：commit 写值，父组件按引擎差异决定是否先弹确认 */
  onTargetChange: (key: string, commit: (key: string) => void) => void;
}

export default function ProxyServiceStep({
  targets,
  onTargetChange,
}: ProxyServiceStepProps) {
  const form = Form.useFormInstance();
  const deployTarget = Form.useWatch("deploy_target", form);
  const warning = targetWarning(targets, deployTarget);

  return (
    <>
      <Form.Item
        label="部署服务"
        name="deploy_target"
        rules={[{ required: true, message: "请选择部署目标服务" }]}
        tooltip="站点配置将立即写入该服务并重载生效"
        extra={targetExtra(targets, false)}
        validateStatus={warning ? "warning" : undefined}
        help={warning}
      >
        <TargetSelect targets={targets} onPick={onTargetChange} />
      </Form.Item>
      <ProxyCommonFields />
    </>
  );
}
