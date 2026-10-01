/**
 * 宿主机 SSH 管理
 *
 * 参考 1Panel 的「主机 → SSH 管理」，一个页面覆盖四类能力：
 * - 登录日志：解析 secure / auth.log / wtmp，识别爆破与异常来源
 * - 密钥管理：root（可指定用户）authorized_keys 的增删启停与密钥对生成
 * - root 登录权限：PermitRootLogin 三档切换
 * - 登录白名单：AllowUsers / DenyUsers
 *
 * 容器部署时挂载宿主机根目录（NGING_HOST_ROOT=/host）即可直接管理宿主机 SSH。
 */
import { Alert, Card, Tabs } from "antd";
import PageTitle from "@/components/PageTitle";
import { useSSH } from "@/hooks/useSSH";
import GuardianTab from "./GuardianTab";
import KeysTab from "./KeysTab";
import LoginLogTab from "./LoginLogTab";
import PrivateKeysTab from "./PrivateKeysTab";
import RootLoginTab from "./RootLoginTab";
import ShellTab from "./ShellTab";
import SSHStatusCard from "./SSHStatusCard";
import WhitelistTab from "./WhitelistTab";
import "./ssh.css";

export default function ManagerSSH() {
  const ssh = useSSH();

  return (
    <div>
      <PageTitle
        title="SSH 管理"
        subTitle="宿主机终端、密钥、SSH 守护、登录日志、root 登录权限与登录白名单"
      />
      {ssh.env && !ssh.env.manage_host && ssh.env.in_container && (
        <Alert
          type="warning"
          showIcon
          className="ssh-alert"
          message="容器未挂载宿主机根目录，当前只能查看容器内 SSH 状态"
          description="如需管理宿主机 SSH，请挂载宿主机根目录并设置 GOPANEL_HOST_ROOT=/host，同时挂载 /var/log 以读取登录日志；也可改为直接在宿主机上安装面板。"
        />
      )}
      {ssh.env?.hint && (
        <Alert
          type="info"
          showIcon
          className="ssh-alert"
          message={ssh.env.hint}
        />
      )}
      <SSHStatusCard
        status={ssh.status}
        env={ssh.env}
        loading={ssh.loading}
        acting={ssh.acting}
        onReloadEnv={ssh.load}
        onRestart={ssh.restart}
      />
      <Card size="small" className="ssh-tabs-card">
        <Tabs
          items={[
            {
              key: "shell",
              label: "宿主机终端",
              children: <ShellTab />,
            },
            {
              key: "keys",
              label: "密钥管理",
              children: <KeysTab env={ssh.env} onRefreshEnv={ssh.load} />,
            },
            {
              key: "private_keys",
              label: "私钥管理",
              children: <PrivateKeysTab env={ssh.env} />,
            },
            {
              key: "root_login",
              label: "root 登录权限",
              children: <RootLoginTab env={ssh.env} onChanged={ssh.restart} />,
            },
            {
              key: "whitelist",
              label: "登录白名单",
              children: <WhitelistTab env={ssh.env} onChanged={ssh.restart} />,
            },
            {
              key: "guardian",
              label: "SSH 守护",
              children: <GuardianTab />,
            },
            {
              key: "login_log",
              label: "登录日志",
              children: <LoginLogTab />,
            },
          ]}
        />
      </Card>
    </div>
  );
}
