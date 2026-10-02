/**
 * 服务管理（主机管理）
 *
 * 集中查看与管理 NGINX / OpenResty / Caddy 与数据库服务：
 *  - 状态查看：是否安装、运行状态、开机自启、版本号（对应 GET /manager/services）
 *  - 生命周期操作：启动 / 停止 / 重启 / 重载 / 开机自启开关
 *    （对应 POST /manager/services/:name/:action，操作前二次确认）
 *  - 配置查看：运行方式、容器挂载的宿主机目录映射、配置文件内容、站点数据
 *  - 多容器实例：同服务存在多个容器时手动选择目标容器（默认 host 网络运行中优先）
 *  - 未安装且无容器的服务不展示，避免满屏「未检测到服务」
 */
import { Button, Card, Select, Space, Tag } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import type { ServiceContainerCandidate } from "@/types/services/response";
import { useServices } from "@/hooks/useServices";
import ServiceActions from "./ServiceActions";
import ServiceConfig from "./ServiceConfig";
import ServicesAlerts from "./ServicesAlerts";
import {
  ServiceEnabledTag,
  ServiceRestartPolicyTag,
  ServiceStateTag,
  formatVersion,
} from "./ServiceStateTag";

/** 多容器实例选择器（候选 > 1 时渲染；选项标注 host 网络/非运行状态） */
function ContainerSelector({
  selected,
  containers,
  onSelect,
}: {
  selected: string;
  containers: ServiceContainerCandidate[];
  onSelect: (containerID: string) => void;
}) {
  return (
    <Space size={8} style={{ marginBottom: 12 }} wrap>
      <span style={{ color: "var(--motrix-text-muted)" }}>目标容器：</span>
      <Select
        size="small"
        style={{ minWidth: 260 }}
        value={selected}
        onChange={(value: string) => onSelect(value)}
        options={(containers ?? []).map((c) => ({
          value: c.id,
          label: (
            <Space size={6}>
              <span>{c.name}</span>
              {c.host_network && <Tag color="green">host 网络</Tag>}
              {c.state !== "running" && <Tag>{c.state}</Tag>}
            </Space>
          ),
        }))}
      />
    </Space>
  );
}

export default function ManagerServices() {
  const services = useServices();
  const list = (services.snapshot?.services ?? [])
    .map((s) => services.overrides[s.name] ?? s)
    // 未安装且无容器候选的服务不展示（清单内其余条目对用户是噪音）
    .filter((s) => s.installed || (s.containers ?? []).length > 0);

  return (
    <div>
      <PageTitle title="服务管理" />
      <ServicesAlerts env={services.snapshot?.environment} />
      <Space direction="vertical" size={16} style={{ width: "100%" }}>
        {list.map((s) => (
          <Card key={s.name}>
            <Card
              size="small"
              title={
                <Space>
                  <span>{s.display_name}</span>
                  <ServiceStateTag status={s} />
                  {s.installed &&
                    (s.run_mode === "docker" ? (
                      <ServiceRestartPolicyTag status={s} />
                    ) : (
                      <ServiceEnabledTag enabled={s.enabled} />
                    ))}
                  {s.version && <Tag>{formatVersion(s.version)}</Tag>}
                </Space>
              }
              extra={
                <Button
                  size="small"
                  icon={<ReloadOutlined />}
                  loading={services.loading}
                  onClick={services.refresh}
                >
                  刷新
                </Button>
              }
            >
              {(s.containers ?? []).length > 1 && (
                <ContainerSelector
                  selected={s.selected_container}
                  containers={s.containers}
                  onSelect={(containerID) =>
                    services.selectContainer(s.name, containerID)
                  }
                />
              )}
              <div
                style={{
                  color: "var(--motrix-text-muted)",
                  marginBottom: 12,
                }}
              >
                {s.description}
                {s.installed
                  ? ` · ${s.run_mode === "docker" ? "容器" : "单元"}：${s.unit}`
                  : " · 未检测到服务"}
              </div>
              <ServiceActions
                status={s}
                busy={services.busyName === s.name}
                onRun={(action, label) => services.run(s.name, action, label)}
              />
            </Card>
            <div style={{ marginTop: 16 }}>
              <ServiceConfig status={s} />
            </div>
          </Card>
        ))}
        {!services.loading && list.length === 0 && (
          <Card>
            <div style={{ color: "var(--motrix-text-muted)" }}>
              暂无可管理的服务
            </div>
          </Card>
        )}
      </Space>
    </div>
  );
}
