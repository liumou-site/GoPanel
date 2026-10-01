/**
 * 系统设置主页面
 * 模板：manager/settings.html + settings/*.html
 * 设置组按 Tab 组织（当前提供：自定义 DNS），后续设置组在 SettingsTabs 中扩展。
 */
import PageTitle from "@/components/PageTitle";
import SettingsTabs from "./SettingsTabs";

export default function ManagerSettings() {
  return (
    <div>
      <PageTitle title="系统设置" />
      <SettingsTabs />
    </div>
  );
}
