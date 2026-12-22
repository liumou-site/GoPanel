/** 已安装应用卡片：图标 + 运行状态 + 版本/端口标签 + 已安装时长 + 电源/卸载操作。
 *  参数 / 备份快捷入口留在标题右侧标签行；导出 / 日志与电源、卸载动作统一在
 *  InstalledActions 内按运行状态动态渲染（导出、日志位于重启与卸载之间）。 */
import { Tag, Tooltip } from "antd";
import {
  AppstoreOutlined,
  ArrowUpOutlined,
  FolderOpenOutlined,
} from "@ant-design/icons";
import InstalledEngineTag from "./InstalledEngineTag";
import { openWorkDirInFileManager } from "./workDirJump";
import InstalledActions, { type StorePowerAction } from "./InstalledActions";
import InstalledQuickActions from "./InstalledQuickActions";
import { useState } from "react";
import type { StoreInstalledItem } from "@/types/store/response";
import { formatDuration } from "@/utils/format";
import { storeVersionText } from "@/utils/storeChannel";
import { buildPortAccessURL } from "@/utils/accessUrl";
import {
  isImageUpgrade,
  shortDigest,
  upgradeBadgeText,
} from "./storeUpgradeText";

export type { StorePowerAction } from "./InstalledActions";

/** 目标版本发布通道 → 标签颜色：正式版绿 / 预发布橙 / 开发版紫 */
function targetChannelColor(channel?: string) {
  switch (channel) {
    case "prerelease":
      return "orange";
    case "dev":
      return "purple";
    default:
      return "green";
  }
}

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
  onInstallProgress,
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
  onInstallProgress: (item: StoreInstalledItem) => void; // 查看当前安装任务进度回调
}) {
  const [iconBroken, setIconBroken] = useState(false);
  /** 安装任务进行中：容器还没有，电源操作与详情暂不可用 */
  const installing = item.status === "installing";
  const ports = item.ports || [];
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
              <Tooltip title="点击查看当前安装任务进度与实时输出">
                <Tag
                  color="processing"
                  style={{ cursor: "pointer" }}
                  onClick={() => onInstallProgress(item)}
                >
                  安装中
                </Tag>
              </Tooltip>
            ) : (
              runStateTag(item.run_state)
            )}
            {item.status === "failed" ? <Tag color="red">异常</Tag> : null}
            {item.upgradable ? (
              <>
                <Tooltip
                  title={
                    isImageUpgrade(item)
                      ? `镜像 ${item.image_ref}${
                          item.target_image_digest
                            ? ` 有更新（本地 ${shortDigest(
                                item.current_image_digest,
                              )} → 远端 ${shortDigest(item.target_image_digest)}）`
                            : " 有更新"
                        }，点击「更新」会先拉取镜像，拉取成功后才落盘配置并重建容器（拉取失败不改动现有服务）`
                      : `有新版本${item.target_tag ? ` ${item.target_tag}` : ""}${
                          item.target_channel_label
                            ? `（${item.target_channel_label}）`
                            : ""
                        }，点击「更新」保留现有参数只替换主程序（下载失败不改动现有服务）`
                  }
                >
                  <Tag color="orange" icon={<ArrowUpOutlined />}>
                    {upgradeBadgeText(item)}
                  </Tag>
                </Tooltip>
                {!isImageUpgrade(item) && item.target_channel_label ? (
                  <Tag color={targetChannelColor(item.target_channel)}>
                    {item.target_channel_label}
                  </Tag>
                ) : null}
              </>
            ) : null}
            {/* 已是最新版本：后端确认当前版本不低于平台最新版时显示 */}
            {!installing && item.is_latest ? (
              <Tooltip
                title={`当前已是平台最新版本${
                  item.latest_version ? ` ${item.latest_version}` : ""
                }`}
              >
                <Tag color="green">已是最新</Tag>
              </Tooltip>
            ) : null}
            {/* 部署形态标签：二进制与原生包均由 systemd 管理，与容器应用区分 */}
            {item.type === "binary" ? (
              <Tag color="purple">二进制</Tag>
            ) : item.type === "package" ? (
              <Tag color="gold">原生包</Tag>
            ) : item.type === "docker" ? (
              <Tag color="cyan">容器</Tag>
            ) : null}
            {/* 容器应用解析到实际归属引擎时显示引擎标签（rootless 附带所属用户） */}
            <InstalledEngineTag item={item} />
            {/* 快捷入口：参数 / 备份 */}
            <InstalledQuickActions
              item={item}
              installing={installing}
              onParams={onParams}
            />
          </span>
        </div>
      </div>
      <div className="store-installed-chips">
        {/* 优先展示实际运行版本（二进制应用 version_arg 探测值）；
            tag 安装的版本自带 v 前缀（v0.3.0），避免拼出 vv0.3.0 */}
        {item.current_version || item.version ? (
          <Tag>
            {item.current_version_source === "probe" ? "实际版本：" : "版本："}
            {storeVersionText(item.current_version || item.version)}
          </Tag>
        ) : null}
        {item.current_version_source === "probe" &&
        item.version &&
        item.current_version !== item.version ? (
          <Tooltip
            title={`安装记录版本 ${storeVersionText(item.version)}（应用内自更新后记录可能落后）`}
          >
            <Tag>记录：{storeVersionText(item.version)}</Tag>
          </Tooltip>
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
            {/* 域名访问（后端节点/上游被反向代理绑定）：https 绿 / http 蓝 */}
            <Tag color={url.startsWith("https://") ? "green" : "blue"}>
              域名：{url.replace(/^https?:\/\//, "")}
            </Tag>
          </a>
        ))}
        {item.category ? <Tag>{item.category}</Tag> : null}
        {item.author ? <Tag>{item.author}</Tag> : null}
        {item.publisher ? <Tag>{item.publisher}</Tag> : null}
      </div>
      {/* 端口与已安装时间同行：端口在前、时长在后（端口块整体移出上方标签行） */}
      <div className="store-installed-dur">
        {ports.length > 0 ? (
          <span className="store-installed-ports">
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
                  <Tag color={p.type === "https" ? "green" : "blue"}>
                    {label}
                  </Tag>
                </a>
              ) : (
                <Tag key={p.port}>{label}</Tag>
              );
            })}
            {ports.length > 3 ? <Tag>+{ports.length - 3}</Tag> : null}
          </span>
        ) : null}
        <span>已安装：{formatDuration(item.installed_at)}</span>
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
        <div
          className="store-installed-dur"
          style={{ cursor: "pointer" }}
          onClick={() => onInstallProgress(item)}
        >
          安装任务在后台执行，点击「安装中」查看实时进度或强制终止
        </div>
      ) : null}
      <InstalledActions
        item={item}
        acting={acting}
        onPower={onPower}
        onUninstall={onUninstall}
        onDetail={onDetail}
        onLogs={onLogs}
        onExport={onExport}
        onUpgrade={onUpgrade}
      />
    </div>
  );
}
