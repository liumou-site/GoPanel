/**
 * 检查更新 / 一键更新弹窗
 *
 * 三步：预览变更 → 下载升级包 → 重启生效。
 *
 *  1. 预览：目标 tag 的发布内容 + 新旧版本对比 + 落盘分区空间（GET /upgrade/preview），
 *     让用户在「点下载」之前就知道这次要换掉什么、空间够不够；
 *  2. 下载：进度轮询（GET /upgrade/progress），失败原因原样摊在弹窗里；
 *  3. 重启：由后端 exec 自身完成，重启后 main.go 最早期调用 upgrade.ApplyPending()
 *     替换程序文件（进程号不变、环境变量与监听端口原地继承）。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Modal, Steps, Typography, message } from "antd";
import {
  checkUpgrade,
  downloadUpgrade,
  getUpgradePreview,
  getUpgradeProgress,
  ignoreUpgradeVersion,
  restartUpgrade,
  unignoreUpgradeVersion,
} from "@/api/upgrade";
import type {
  UpgradeInfo,
  UpgradePreview,
  UpgradeProgress,
} from "@/types/upgrade/response";
import { reportError } from "@/utils/error";
import { waitForPanelAndRedirect } from "@/utils/restart";
import UpgradeActions from "./UpgradeActions";
import UpgradeDownload from "./UpgradeDownload";
import UpgradePreviewPanel from "./UpgradePreview";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

/** 下载进度轮询间隔（毫秒） */
const POLL_INTERVAL = 800;

/** 流程步骤（预览 / 下载 / 重启） */
const STEPS = [
  { title: "预览变更" },
  { title: "下载升级包" },
  { title: "重启生效" },
];

export default function UpgradeModal({ open, onClose }: Props) {
  const [info, setInfo] = useState<UpgradeInfo | null>(null);
  const [preview, setPreview] = useState<UpgradePreview | null>(null);
  const [progress, setProgress] = useState<UpgradeProgress | null>(null);
  const [loading, setLoading] = useState(false);
  const [downloading, setDownloading] = useState(false);
  const [restarting, setRestarting] = useState(false);
  const [error, setError] = useState("");
  const timerRef = useRef<number | null>(null);

  const stopPolling = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current);
      timerRef.current = null;
    }
  }, []);

  /** 拉一次预览：检查结果、新旧对比与磁盘空间都在同一个响应里 */
  const loadPreview = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const res = await getUpgradePreview();
      setPreview(res);
      setInfo(res.info);
    } catch (e) {
      setError(reportError(e, "检查更新"));
    } finally {
      setLoading(false);
    }
  }, []);

  /** 轮询升级进度：下载结束后停止 */
  const startPolling = useCallback(() => {
    stopPolling();
    timerRef.current = window.setInterval(async () => {
      try {
        const res = await getUpgradeProgress();
        setProgress(res.progress);
        if (!res.progress.active) {
          stopPolling();
          setDownloading(false);
          if (res.progress.status === "downloaded") {
            // 重新检查一次，让弹窗展示「待重启生效」提示
            setInfo(await checkUpgrade());
          } else if (res.progress.status === "error") {
            // 下载失败（磁盘空间不足、写入失败等）：把后端给的原因直接摊在弹窗里，
            // 否则进度条一停，用户只知道「没成」却不知道为什么
            setError(res.progress.message || "升级包下载失败");
          }
        }
      } catch (e) {
        stopPolling();
        setDownloading(false);
        reportError(e, "查询升级进度失败");
      }
    }, POLL_INTERVAL);
  }, [stopPolling]);

  useEffect(() => {
    if (!open) {
      stopPolling();
      return;
    }
    setProgress(null);
    setDownloading(false);
    setPreview(null);
    void loadPreview();
    // 打开时同步一次进度（可能有上次下载完成、尚未重启的升级包）
    getUpgradeProgress()
      .then((res) => setProgress(res.progress))
      .catch(() => undefined);
  }, [open, loadPreview, stopPolling]);

  useEffect(() => stopPolling, [stopPolling]);

  async function handleDownload() {
    if (!info) return;
    setDownloading(true);
    setError("");
    setProgress({
      status: "downloading",
      message: "正在连接发布服务器…",
      percent: 0,
      current: 0,
      total: 0,
      active: true,
      updated_at: Date.now() / 1000,
    });
    try {
      await downloadUpgrade(info.download_url);
      startPolling();
    } catch (e) {
      setDownloading(false);
      setProgress(null);
      setError(reportError(e, "下载升级包"));
    }
  }

  /** 重启面板：由后端 exec 自身完成，重启后启动最早期替换程序文件；
   *  恢复后自动跳转到安全入口登录地址（未启用安全入口则回当前页） */
  async function handleRestart() {
    setRestarting(true);
    setError("");
    try {
      const res = await restartUpgrade();
      message.success(res.message || "面板正在重启，稍后将自动跳转到登录入口");
      waitForPanelAndRedirect(res.login_url ?? "");
    } catch (e) {
      setRestarting(false);
      setError(reportError(e, "重启面板"));
    }
  }

  async function handleIgnore() {
    if (!info?.latest_version) return;
    try {
      await ignoreUpgradeVersion(info.latest_version);
      await loadPreview();
    } catch (e) {
      setError(reportError(e, "忽略版本"));
    }
  }

  async function handleUnignore() {
    if (!info?.latest_version) return;
    try {
      await unignoreUpgradeVersion(info.latest_version);
      await loadPreview();
    } catch (e) {
      setError(reportError(e, "取消忽略"));
    }
  }

  const downloaded = progress?.status === "downloaded";
  const step = downloaded ? 2 : downloading ? 1 : 0;
  const hasUpdate = !!info?.has_update;

  return (
    <Modal
      open={open}
      title={hasUpdate ? "更新面板" : "检查更新"}
      width={760}
      onCancel={downloading ? undefined : onClose}
      footer={null}
      destroyOnHidden
    >
      {error ? (
        <Alert
          type="error"
          showIcon
          title={error}
          style={{ marginBottom: 12 }}
        />
      ) : null}

      {/* 没有新版本时不摆步骤条：此时只有「已是最新」一个结论，不是一次升级流程 */}
      {hasUpdate ? (
        <Steps
          size="small"
          current={step}
          items={STEPS}
          style={{ marginBottom: 16 }}
        />
      ) : null}

      {loading ? (
        <Typography.Text type="secondary">正在获取版本信息…</Typography.Text>
      ) : null}

      {!loading && step === 0 ? (
        hasUpdate && preview ? (
          <>
            {info?.ignored ? (
              <Alert
                type="warning"
                showIcon
                title={info.message}
                style={{ marginBottom: 12 }}
              />
            ) : null}
            <UpgradePreviewPanel preview={preview} />
            {preview.can_upgrade ? null : (
              <Alert
                type="warning"
                showIcon
                style={{ marginTop: 12 }}
                title={
                  info?.method === "binary"
                    ? "当前平台没有可用的升级附件，请到发布页面手动下载"
                    : "当前部署方式不支持在线升级，请到发布页面手动下载后按部署方式更新"
                }
              />
            )}
          </>
        ) : (
          <Alert
            // 取不到最新版本号 = 检查本身没成功（网络/仓库不可达），不能报成「已是最新」
            type={info?.latest_version ? "success" : "warning"}
            showIcon
            title={info?.message || "尚未获取版本信息"}
          />
        )
      ) : null}

      {step === 1 ? <UpgradeDownload info={info} progress={progress} /> : null}

      {step === 2 ? (
        <Alert
          type="success"
          showIcon
          title="升级包已下载完成"
          description={`重启面板后自动完成替换${
            info?.target_path ? `（程序路径：${info.target_path}）` : ""
          }`}
        />
      ) : null}

      <UpgradeActions
        step={step}
        info={info}
        preview={preview}
        loading={loading}
        downloading={downloading}
        restarting={restarting}
        onDownload={handleDownload}
        onRestart={handleRestart}
        onIgnore={handleIgnore}
        onUnignore={handleUnignore}
        onRecheck={loadPreview}
      />
    </Modal>
  );
}
