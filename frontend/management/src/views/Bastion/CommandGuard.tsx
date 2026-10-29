/**
 * 敏感命令管控面板（规则 + 历史命令审计 + 水印设置）
 *
 * 三个页签同属一块「堡垒机安全」能力：
 * - 敏感命令：命中即拦（尽力而为，脚本 / base64 等可绕过）
 * - 历史命令：所有命令行留痕，含拦截记录
 * - 终端水印：前端浮层，给截图外传留溯源线索
 */
import { Card, Tabs, type TabsProps } from "antd";
import CommandRulePanel from "./CommandRulePanel";
import CommandAuditPanel from "./CommandAuditPanel";
import WatermarkPanel from "./WatermarkPanel";

/** 三个页签（destroyInactiveTabPane：切回才重新拉数据，避免空转请求） */
const tabs: TabsProps["items"] = [
  { key: "rules", label: "敏感命令", children: <CommandRulePanel /> },
  { key: "audits", label: "历史命令", children: <CommandAuditPanel /> },
  { key: "watermark", label: "终端水印", children: <WatermarkPanel /> },
];

export default function CommandGuard() {
  return (
    <Card className="bastion-guard" size="small">
      <Tabs items={tabs} destroyInactiveTabPane />
    </Card>
  );
}
