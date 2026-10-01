/**
 * 检查更新弹窗
 *
 * 交互对齐 ip-switching 项目的自更新体验：
 *  检查 → 发现新版本 → 下载（进度条）→ 重启面板生效
 *
 * 平台差异：面板运行在 Linux 服务器上，二进制部署时「下载 + 重启面板」
 * 即可完成升级——重启由后端 exec 自身进程完成（进程号不变、环境变量与监听
 * 端口原地继承），重启后由 main.go 最早期调用 upgrade.ApplyPending() 替换程序文件；
 * 容器部署则引导拉取新镜像并重建容器，不做就地替换。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Button, Modal, Space, message } from "antd";
import {
  checkUpgrade,
  downloadUpgrade,
  getUpgradeProgress,
  ignoreUpgradeVersion,
  restartUpgrade,
  unignoreUpgradeVersion,
} from "@/api/upgrade";
import type { UpgradeInfo, UpgradeProgress } from "@/types/upgrade/response";
import { reportError } from "@/utils/error";
import { waitForPanelAndRedirect } from "@/utils/restart";
import UpgradeVersionInfo from "./UpgradeVersionInfo";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

/** 容器镜像地址（与后端 bootconfig.ContainerImage 默认值一致） */
const CONTAINER_IMAGE = "docker.cnb.cool/liumou_site/gopanel/backend:latest";

/** 下载进度轮询间隔（毫秒） */
const POLL_INTERVAL = 800;

export default function UpgradeModal({ open, onClose }: Props) {
  const [info, setInfo] = useState<UpgradeInfo | null>(null);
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
          }
        }
      } catch (e) {
        stopPolling();
        setDownloading(false);
        reportError(e, "查询升级进度失败");
      }
    }, POLL_INTERVAL);
  }, [stopPolling]);

  const check = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const result = await checkUpgrade();
      setInfo(result);
    } catch (e) {
      setError(reportError(e, "检查更新"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!open) {
      stopPolling();
      return;
    }
    setProgress(null);
    setDownloading(false);
    check();
    // 打开时同步一次进度（可能有上次下载完成、尚未重启的升级包）
    getUpgradeProgress()
      .then((res) => setProgress(res.progress))
      .catch(() => undefined);
  }, [open, check, stopPolling]);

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
      setInfo(await checkUpgrade());
    } catch (e) {
      setError(reportError(e, "忽略版本"));
    }
  }

  async function handleUnignore() {
    if (!info?.latest_version) return;
    try {
      await unignoreUpgradeVersion(info.latest_version);
      setInfo(await checkUpgrade());
    } catch (e) {
      setError(reportError(e, "取消忽略"));
    }
  }

  const downloaded = progress?.status === "downloaded";

  return (
    <Modal
      open={open}
      title="检查更新"
      onCancel={downloading ? undefined : onClose}
      footer={null}
      destroyOnClose
    >
      {error ? (
        <Alert
          type="error"
          showIcon
          message={error}
          style={{ marginBottom: 12 }}
        />
      ) : null}

      <Space direction="vertical" size={12} style={{ width: "100%" }}>
        <UpgradeVersionInfo
          info={info}
          loading={loading}
          downloading={downloading}
          progress={progress}
        />

        {downloaded && info?.method === "docker" ? (
          <Alert
            type="info"
            showIcon
            message="容器部署无法就地替换程序"
            description={`请在宿主机执行 docker pull ${CONTAINER_IMAGE} && docker compose up -d 重建容器`}
          />
        ) : null}

        <Space wrap>
          {info?.has_update && info.method === "binary" && !downloaded ? (
            <Button
              type="primary"
              loading={downloading}
              onClick={handleDownload}
            >
              下载 v{info.latest_version}
            </Button>
          ) : null}
          {downloaded && info?.method === "binary" ? (
            <Button
              type="primary"
              danger
              loading={restarting}
              onClick={handleRestart}
            >
              重启面板并生效
            </Button>
          ) : null}
          {info?.release_url ? (
            <Button
              href={info.release_url}
              target="_blank"
              type={info.method === "binary" ? "default" : "primary"}
            >
              {info.method === "binary" ? "查看发布页面" : "前往下载新版本"}
            </Button>
          ) : null}
          {info?.has_update && info.ignored ? (
            <Button onClick={handleUnignore}>取消忽略该版本</Button>
          ) : null}
          {info?.has_update && !info.ignored ? (
            <Button onClick={handleIgnore}>忽略此版本</Button>
          ) : null}
          <Button onClick={check} loading={loading}>
            重新检查
          </Button>
        </Space>
      </Space>
    </Modal>
  );
}
