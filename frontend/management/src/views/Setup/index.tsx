import { useEffect, useState } from "react";
import { Alert, Button, Card, Steps, Typography } from "antd";
import { useNavigate } from "react-router-dom";
import { useAuth } from "@/context/AuthContext";
import { useSetupInstall } from "@/hooks/useSetupInstall";
import AdminForm from "./components/AdminForm";
import InstallProgress from "./components/InstallProgress";

export default function Setup() {
  const navigate = useNavigate();
  const { dbType, dbDatabase } = useAuth();
  const [current, setCurrent] = useState(0);
  const install = useSetupInstall();

  const onAdminFinish = (values: Record<string, unknown>) => {
    void install.submitAdmin(values);
  };

  // 安装成功后自动进入「完成」步骤
  if (install.finished && current !== 2) setCurrent(2);

  // 安装成功后自动跳转到安全登录入口：后端在 setup/admin 成功响应中下发
  // loginPath（如 /x7k2m9qd/login），未启用安全入口时回退常规 /login。
  // replace 跳转，避免按返回键退回安装向导。
  useEffect(() => {
    if (install.finished) {
      const target = install.loginPath || "/login";
      console.log("[GoPanel] 安装完成，跳转登录入口:", target);
      navigate(target, { replace: true });
    }
  }, [install.finished, install.loginPath, navigate]);

  const steps = [
    { title: "环境检测" },
    { title: "设置管理员" },
    { title: "完成" },
  ];

  const errorAlert = install.installError ? (
    <Alert
      message={install.installError}
      type="error"
      showIcon
      style={{ marginBottom: 16 }}
      closable
      onClose={() => install.setInstallError("")}
    />
  ) : null;

  return (
    <div className="login-page">
      <Card style={{ width: 560 }}>
        <Typography.Title level={3} style={{ textAlign: "center" }}>
          系统安装
        </Typography.Title>
        <Steps current={current} items={steps} style={{ marginBottom: 24 }} />
        {current === 0 && (
          <>
            <Alert
              message={`数据库已连接：${dbType || "未知类型"} · ${dbDatabase || "未知库名"}`}
              description="连接信息来自环境变量（GOPANEL_DB_*）配置，无需在此填写；点击下一步直接设置管理员账号。"
              type="success"
              showIcon
              style={{ marginBottom: 16 }}
            />
            <Alert
              message="环境检测通过"
              type="success"
              showIcon
              style={{ marginBottom: 16 }}
            />
            <Button type="primary" block onClick={() => setCurrent(1)}>
              下一步
            </Button>
          </>
        )}
        {current === 1 && (
          <>
            {errorAlert}
            {install.installing ? (
              <InstallProgress
                progress={install.progress}
                progressInfo={install.progressInfo}
              />
            ) : (
              <AdminForm loading={install.loading} onFinish={onAdminFinish} />
            )}
          </>
        )}
        {current === 2 && (
          <>
            <Alert message="安装成功！" type="success" showIcon />
            <Button
              type="primary"
              block
              style={{ marginTop: 16 }}
              onClick={() => navigate(install.loginPath || "/login")}
            >
              前往登录
            </Button>
          </>
        )}
      </Card>
    </div>
  );
}
