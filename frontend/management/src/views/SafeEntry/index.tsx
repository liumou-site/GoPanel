/**
 * 安全入口
 *
 * 为登录页生成随机访问路径，避免后台端口被直接扫描到登录页；
 * 启用后必须通过 `/<随机路径>/login` 才能进入登录页，
 * 直接访问 `/`、`/login` 均返回 404。
 */
import { Alert, Card } from "antd";
import PageTitle from "@/components/PageTitle";
import { useAuth } from "@/context/AuthContext";
import { copyLoginUrl, useSafeEntry } from "@/hooks/useSafeEntry";
import SafeEntryInfoCard from "./SafeEntryInfoCard";
import SafeEntryResetCard from "./SafeEntryResetCard";

export default function ManagerSafeEntry() {
  const { loginPath } = useAuth();
  const entry = useSafeEntry();

  return (
    <div>
      <PageTitle
        title="安全入口"
        subTitle="为登录页生成随机访问路径，隐藏后台入口"
      />
      <Card style={{ marginBottom: 16 }}>
        <Alert
          type={entry.info?.enabled ? "success" : "warning"}
          showIcon
          message={
            entry.info?.enabled
              ? "安全入口已启用：仅随机路径可访问登录页"
              : "安全入口未启用：任何人均可通过端口直接访问登录页"
          }
          description="启用后访问根路径或 /login 将返回 404；忘记路径时可在服务器执行 `./GoPanel -se` 查看，或执行 `./GoPanel -sr` 重置。"
        />
      </Card>
      <SafeEntryInfoCard
        info={entry.info}
        loading={entry.loading}
        toggling={entry.toggling}
        loginPath={loginPath}
        onToggle={entry.toggle}
        onCopy={copyLoginUrl}
      />
      <SafeEntryResetCard resetting={entry.resetting} onReset={entry.reset} />
    </div>
  );
}
