/**
 * 服务管理（宿主机）
 *
 * 仅管理宿主机直接安装的服务（systemd / 裸二进制）：
 *  - 状态查看：是否安装、运行状态、开机自启、版本号（对应 GET /manager/services）
 *  - 生命周期操作：启动 / 停止 / 重启 / 重载 / 开机自启开关（操作前二次确认）
 *  - 配置查看：配置文件内容与站点数据
 *  - 在线安装：caddy / nginx / fail2ban 经系统包管理器直装，弹窗实时展示安装输出
 *  - Fail2ban 封禁概览：各 jail 的封禁数与 IP 清单
 * 容器实例的管理在 Docker 模块完成，本页不再展示容器形态服务。
 */
import { useState } from "react";
import { Card, Space } from "antd";
import PageTitle from "@/components/PageTitle";
import { useServices } from "@/hooks/useServices";
import { ServiceAction } from "@/types/services/response";
import ServicesAlerts from "./ServicesAlerts";
import ServiceCard from "./ServiceCard";
import Fail2banJailsModal from "./Fail2banJailsModal";
import InstallTaskModal from "./InstallTaskModal";

/** 支持在线安装的服务（未安装时也展示卡片，提供安装入口） */
const INSTALLABLE = new Set(["caddy", "nginx", "fail2ban"]);

export default function ManagerServices() {
  const services = useServices();
  // 宿主机原生安装的服务；支持在线安装的服务未安装时也展示（提供安装按钮）
  const list = (services.snapshot?.services ?? []).filter(
    (s) => s.installed || INSTALLABLE.has(s.name),
  );
  // 在线安装任务弹窗（taskId 非空时打开）与 Fail2ban 封禁概览弹窗
  const [installTask, setInstallTask] = useState<{
    id: string;
    name: string;
  } | null>(null);
  const [jailsOpen, setJailsOpen] = useState(false);

  const startInstall = async (name: string) => {
    const taskId = await services.install(name);
    if (taskId) {
      setInstallTask({ id: taskId, name });
    }
  };

  return (
    <div>
      <PageTitle
        title="服务管理"
        subTitle="仅管理宿主机直接安装的服务；容器实例请前往容器管理"
      />
      <ServicesAlerts env={services.snapshot?.environment} />
      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        {list.map((s) => (
          <ServiceCard
            key={s.name}
            status={s}
            busy={services.busyName === s.name}
            installing={services.installing === s.name}
            onRun={(action: ServiceAction, label: string) =>
              services.run(s.name, action, label)
            }
            onInstall={() => startInstall(s.name)}
            onShowJails={() => setJailsOpen(true)}
          />
        ))}
        {!services.loading && list.length === 0 && (
          <Card>
            <div style={{ color: "var(--text-2)" }}>暂无可管理的服务</div>
          </Card>
        )}
      </Space>
      <InstallTaskModal
        task={installTask}
        onDone={services.refresh}
        onClose={() => setInstallTask(null)}
      />
      <Fail2banJailsModal
        open={jailsOpen}
        onClose={() => setJailsOpen(false)}
      />
    </div>
  );
}
