/** 已安装应用卡片操作区：一键更新 / 启动 / 停止 / 重启 / 导出 / 日志 / 卸载 / 详情。
 *
 *  电源按钮按运行状态动态渲染，只出现此刻真正能执行的那一个：
 *  运行中（含启动中 / 健康异常）不出现「启动」，未运行（含启动失败）不出现「停止」；
 *  停止与重启都只对运行中的实例有意义，所以随「停止」一起出现、一起隐藏。
 *  安装中、编排缺失没有可执行动作，整组电源按钮都不渲染。 */
import { Button, Tooltip } from "antd";
import {
  ArrowUpOutlined,
  DeleteOutlined,
  ExportOutlined,
  EyeOutlined,
  FileTextOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  StopOutlined,
} from "@ant-design/icons";
import type { StoreInstalledItem } from "@/types/store/response";

export type StorePowerAction = "start" | "stop" | "restart";

interface Props {
  item: StoreInstalledItem; /** 已安装应用数据（必填） */
  acting: string; /** 进行中的操作（"" 表示空闲，否则为 start/stop/restart/upgrade） */
  onPower: (item: StoreInstalledItem, action: StorePowerAction) => void; // 电源操作回调（必填）
  onUninstall: (item: StoreInstalledItem) => void; // 卸载回调（必填）
  onDetail: (item: StoreInstalledItem) => void; // 详情回调（必填）
  onLogs: (item: StoreInstalledItem) => void; // 日志回调（必填）
  onExport: (item: StoreInstalledItem) => void; // 导出离线安装包回调（必填）
  onUpgrade: (item: StoreInstalledItem) => void; // 一键更新回调（仅可升级时调用）
}

export default function InstalledActions({
  item,
  acting,
  onPower,
  onUninstall,
  onDetail,
  onLogs,
  onExport,
  onUpgrade,
}: Props) {
  /** 安装任务进行中：容器还没建起来，电源与详情都不可用 */
  const installing = item.status === "installing";
  // starting / unhealthy 时容器仍在运行：电源操作按已启动处理
  const running =
    item.run_state === "running" ||
    item.run_state === "starting" ||
    item.run_state === "unhealthy";
  const powerReady = !installing && item.run_state !== "missing";
  const showStart = powerReady && !running;
  const showStop = powerReady && running;
  const binary = item.type === "binary" || item.type === "package";
  return (
    <div className="store-installed-actions">
      {/* 一键更新：保留安装时的自定义参数，只替换主程序（可升级时置顶显示） */}
      {item.upgradable && !installing ? (
        <Tooltip title="更新到最新版本：保留已配置的参数，仅替换主程序；下载或拉取失败不改变现有服务">
          <Button
            size="small"
            type="primary"
            icon={<ArrowUpOutlined />}
            loading={acting === "upgrade"}
            onClick={() => onUpgrade(item)}
          >
            一键更新
          </Button>
        </Tooltip>
      ) : null}
      {showStart ? (
        <Tooltip
          title={
            binary ? "启动（systemctl start）" : "启动（docker compose up -d）"
          }
        >
          <Button
            size="small"
            icon={<PlayCircleOutlined />}
            loading={acting === "start"}
            onClick={() => onPower(item, "start")}
          >
            启动
          </Button>
        </Tooltip>
      ) : null}
      {showStop ? (
        <>
          <Tooltip
            title={
              binary ? "停止（systemctl stop）" : "停止（docker compose stop）"
            }
          >
            <Button
              size="small"
              icon={<PauseCircleOutlined />}
              loading={acting === "stop"}
              onClick={() => onPower(item, "stop")}
            >
              停止
            </Button>
          </Tooltip>
          <Tooltip
            title={
              binary
                ? "重启（systemctl restart）"
                : "重启（docker compose restart）"
            }
          >
            <Button
              size="small"
              icon={<ReloadOutlined />}
              loading={acting === "restart"}
              onClick={() => onPower(item, "restart")}
            >
              重启
            </Button>
          </Tooltip>
        </>
      ) : null}
      {/* 导出 / 日志紧随电源操作（重启之后）、位于卸载之前 */}
      <Tooltip title="导出离线安装包（仅当前主机架构，可导入其他机器离线安装）">
        <Button
          size="small"
          icon={<ExportOutlined />}
          disabled={installing}
          onClick={() => onExport(item)}
        >
          导出
        </Button>
      </Tooltip>
      <Tooltip title="查看应用日志">
        <Button
          size="small"
          icon={<FileTextOutlined />}
          onClick={() => onLogs(item)}
        >
          日志
        </Button>
      </Tooltip>
      <Button
        size="small"
        danger
        icon={<StopOutlined />}
        onClick={() => onUninstall(item)}
      >
        卸载
      </Button>
      <Button
        size="small"
        icon={<EyeOutlined />}
        onClick={() => onDetail(item)}
      >
        详情
      </Button>
      {item.status === "failed" ? (
        <Button
          size="small"
          type="link"
          danger
          icon={<DeleteOutlined />}
          onClick={() => onUninstall(item)}
        >
          重试卸载
        </Button>
      ) : null}
    </div>
  );
}
