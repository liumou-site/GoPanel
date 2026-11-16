/** 已安装应用卡片：图标 + 运行状态 + 版本/端口标签 + 已安装时长 + 电源/卸载操作。
 *  日志 / 参数这类「查看类」快捷入口跟在标题右侧的标签行，避免全挤到下方操作区把卡片撑高。 */
import { Button, Tag, Tooltip } from "antd";
import { ArrowUpOutlined, FolderOpenOutlined } from "@ant-design/icons";
import { openWorkDirInFileManager } from "./workDirJump";
import {
  AppstoreOutlined,
  DeleteOutlined,
  EyeOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  StopOutlined,
} from "@ant-design/icons";
import InstalledQuickActions from "./InstalledQuickActions";
import { useState } from "react";
import type { StoreInstalledItem } from "@/types/store/response";
import { formatDuration } from "@/utils/format";
import { storeVersionText } from "@/utils/storeChannel";
import { buildPortAccessURL } from "@/utils/accessUrl";

export type StorePowerAction = "start" | "stop" | "restart";

/** 运行状态 → 状态标签（starting / unhealthy 由健康检查探测得出；
 * failed 为 systemd 服务启动失败状态） */
function runStateTag(state: StoreInstalledItem["run_state"]) {
  switch (state) {
    case "running":
      return <Tag color="green">已启动</Tag>;
    case "starting":
      return <Tag color="orange">启动中</Tag>;
    case "unhealthy":
      return <Tag color="red">健康异常</Tag>;
    case "failed":
      return <Tag color="red">运行异常</Tag>;
    case "stopped":
      return <Tag>已停止</Tag>;
    case "missing":
      return <Tag color="red">编排缺失</Tag>;
    default:
      return <Tag color="orange">状态未知</Tag>;
  }
}

export default function InstalledCard({
  item,
  accessAddress,
  acting,
  onPower,
  onUninstall,
  onDetail,
  onLogs,
  onInfo,
  onParams,
  onExport,
  onUpgrade,
}: {
  item: StoreInstalledItem; /** 已安装应用数据（必填） */
  accessAddress: string; /** 系统设置的访问地址（端口跳转 URL 拼接，空=回退当前主机） */
  acting: string; /** 进行中的操作（"" 表示空闲，否则为 start/stop/restart/upgrade） */
  onPower: (item: StoreInstalledItem, action: StorePowerAction) => void; // 电源操作回调（必填）
  onUninstall: (item: StoreInstalledItem) => void; // 卸载回调（必填）
  onDetail: (item: StoreInstalledItem) => void; // 详情回调（必填）
  onLogs: (item: StoreInstalledItem) => void; // 日志回调（必填）
  onInfo: (item: StoreInstalledItem) => void; // 应用信息回调（点击应用名称，必填）
  onParams: (item: StoreInstalledItem) => void; // 安装参数变量回调（必填）
  onExport: (item: StoreInstalledItem) => void; // 导出离线安装包回调（必填）
  onUpgrade: (item: StoreInstalledItem) => void; // 一键更新回调（仅可升级时调用）
}) {
  const [iconBroken, setIconBroken] = useState(false);
  /** 安装任务进行中：容器还没有，电源操作与详情暂不可用 */
  const installing = item.status === "installing";
  // starting / unhealthy 时容器仍在运行：电源操作按已启动处理
  const running =
    item.run_state === "running" ||
    item.run_state === "starting" ||
    item.run_state === "unhealthy";
  const operable = item.run_state !== "missing" && !installing;
  const ports = item.ports || [];
  const binary = item.type === "binary";
  return (
    <div className="store-installed-card">
      <div className="store-installed-head">
        {item.icon && !iconBroken ? (
          <img
            className="store-installed-icon"
            src={item.icon}
            alt={item.app_name || item.ident}
            onError={() => setIconBroken(true)}
          />
        ) : (
          <div className="store-installed-icon store-installed-icon-fallback">
            <AppstoreOutlined />
          </div>
        )}
        <div className="store-installed-title">
          <Tooltip title="点击查看应用信息">
            <span
              className="store-installed-name store-installed-name-link"
              onClick={() => onInfo(item)}
            >
              {item.app_name || item.ident}
            </span>
          </Tooltip>
          <span className="store-installed-tags">
            {installing ? (
              <Tag color="processing">安装中</Tag>
            ) : (
              runStateTag(item.run_state)
            )}
            {item.status === "failed" ? <Tag color="red">异常</Tag> : null}
            {item.upgradable ? (
              <Tooltip title="商店有新版本，可重新安装升级">
                <Tag color="orange" icon={<ArrowUpOutlined />}>
                  可升级
                </Tag>
              </Tooltip>
            ) : null}
            {/* 部署形态标签：二进制应用由 systemd 管理（与容器应用区分） */}
            {item.type === "binary" ? (
              <Tag color="purple">二进制</Tag>
            ) : item.type === "docker" ? (
              <Tag color="cyan">容器</Tag>
            ) : null}
            {/* 快捷入口：日志 / 参数 / 导出 / 备份（查看类按钮留在标签行，下方操作区只放动作） */}
            <InstalledQuickActions
              item={item}
              installing={installing}
              onLogs={onLogs}
              onParams={onParams}
              onExport={onExport}
            />
          </span>
        </div>
      </div>
      <div className="store-installed-chips">
        {/* tag 安装的记录版本自带 v 前缀（v0.3.0），避免拼出 vv0.3.0 */}
        {item.version ? (
          <Tag>
            版本：
            {storeVersionText(item.version)}
          </Tag>
        ) : null}
        {(item.proxy_urls || []).slice(0, 2).map((url) => (
          <a
            key={url}
            className="store-port-link"
            href={url}
            target="_blank"
            rel="noreferrer noopener"
            title={`通过反向代理打开 ${url}`}
          >
            {/* 域名访问（反向代理绑定）：https 绿 / http 蓝 */}
            <Tag color={url.startsWith("https://") ? "green" : "blue"}>
              {url.replace(/^https?:\/\//, "")}
            </Tag>
          </a>
        ))}
        {ports.slice(0, 3).map((p) => {
          const url = buildPortAccessURL(accessAddress, p.port, p.type);
          // 非 Web 端口（tcp / udp）只展示纯端口号；Web 端口才拼接可点击链接
          const web = p.type === "http" || p.type === "https";
          const label = web ? `端口：${p.port}` : String(p.port);
          return url ? (
            <a
              key={p.port}
              className="store-port-link"
              href={url}
              target="_blank"
              rel="noreferrer noopener"
              title={`打开 ${url}`}
            >
              {/* http 蓝 / https 绿 */}
              <Tag color={p.type === "https" ? "green" : "blue"}>{label}</Tag>
            </a>
          ) : (
            <Tag key={p.port}>{label}</Tag>
          );
        })}
        {ports.length > 3 ? <Tag>+{ports.length - 3}</Tag> : null}
        {item.category ? <Tag>{item.category}</Tag> : null}
        {item.author ? <Tag>{item.author}</Tag> : null}
        {item.publisher ? <Tag>{item.publisher}</Tag> : null}
      </div>
      <div className="store-installed-dur">
        已安装：{formatDuration(item.installed_at)}
      </div>
      <div className="store-installed-dir">
        <Tooltip title="在文件管理中打开该目录">
          <span
            className="store-installed-dir-link"
            onClick={() =>
              openWorkDirInFileManager(item.work_dir_abs || item.work_dir)
            }
          >
            <FolderOpenOutlined />
            {/* 绝对路径优先展示；老数据未补字段时退回相对路径 */}
            {item.work_dir_abs || item.work_dir}
          </span>
        </Tooltip>
      </div>
      {installing ? (
        <div className="store-installed-dur">
          安装任务在后台执行，可在「任务中心」查看实时进度或强制终止
        </div>
      ) : null}
      <div className="store-installed-actions">
        {/* 一键更新：保留安装时的自定义参数，只替换主程序（可升级时置顶显示） */}
        {item.upgradable && !installing ? (
          <Tooltip title="更新到最新版本：保留已配置的参数，仅替换主程序">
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
        <Tooltip
          title={
            binary ? "启动（systemctl start）" : "启动（docker compose up -d）"
          }
        >
          <Button
            size="small"
            icon={<PlayCircleOutlined />}
            disabled={running || !operable}
            loading={acting === "start"}
            onClick={() => onPower(item, "start")}
          >
            启动
          </Button>
        </Tooltip>
        <Tooltip
          title={
            binary ? "停止（systemctl stop）" : "停止（docker compose stop）"
          }
        >
          <Button
            size="small"
            icon={<PauseCircleOutlined />}
            disabled={!running || !operable}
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
            disabled={!running || !operable}
            loading={acting === "restart"}
            onClick={() => onPower(item, "restart")}
          >
            重启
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
    </div>
  );
}
