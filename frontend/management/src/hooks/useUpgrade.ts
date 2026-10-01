/** 系统升级数据逻辑：静默/手动检查更新 + 更新通道切换 + 手动上传升级包（含可选摘要校验） */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  checkUpgrade,
  setUpgradeChannel,
  uploadUpgradePackage,
} from "@/api/upgrade";
import type { UpgradeInfo } from "@/types/upgrade/response";
import { reportError } from "@/utils/error";

export function useUpgrade() {
  const [info, setInfo] = useState<UpgradeInfo | null>(null);
  const [checking, setChecking] = useState(false);
  const [channel, setChannel] = useState("");
  const [changing, setChanging] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [checksum, setChecksum] = useState("");
  const [progress, setProgress] = useState(0);
  const [uploading, setUploading] = useState(false);

  /** 应用一次检查结果（版本信息 + 通道） */
  const applyInfo = useCallback((result: UpgradeInfo) => {
    setInfo(result);
    if (result.channel) {
      setChannel(result.channel);
    }
  }, []);

  /** 静默刷新版本信息（失败只记日志，不打扰用户） */
  const refreshSilently = useCallback(() => {
    return checkUpgrade()
      .then(applyInfo)
      .catch((e) => reportError(e, "检查更新失败"));
  }, [applyInfo]);

  /** 进入页面即静默检查一次，便于直接看到当前是否已有新版本 */
  useEffect(() => {
    refreshSilently();
  }, [refreshSilently]);

  const check = useCallback(async () => {
    setChecking(true);
    try {
      const result = await checkUpgrade();
      applyInfo(result);
      if (!result.has_update) {
        message.success(result.message);
      }
    } catch (e) {
      message.error(reportError(e, "检查更新"));
    } finally {
      setChecking(false);
    }
  }, [applyInfo]);

  /** 切换更新通道（stable 稳定版 / dev 开发版），成功后按新通道静默重新检查 */
  const changeChannel = useCallback(
    async (next: string) => {
      if (!next || next === channel) {
        return;
      }
      setChanging(true);
      try {
        const res = await setUpgradeChannel(next);
        setChannel(res.channel);
        message.success(`已切换到${res.label}通道`);
        await refreshSilently();
      } catch (e) {
        message.error(reportError(e, "切换更新通道"));
      } finally {
        setChanging(false);
      }
    },
    [channel, refreshSilently],
  );

  /**
   * 上传升级文件（.tar.gz 压缩包，与在线下载的发布附件一致）。
   *
   * 填写了摘要就交给后端比对（对不上直接拒绝）；没填则后端只校验包内二进制格式，
   * 此时用 warning 提示用户自己去发布页核对，别让人以为已经校验过了。
   */
  const upload = useCallback(async () => {
    if (!file) {
      message.warning("请先选择升级文件（.tar.gz 压缩包）");
      return;
    }
    setUploading(true);
    setProgress(0);
    const fd = new FormData();
    fd.append("upload", "1");
    fd.append("file", file);
    if (checksum.trim()) {
      fd.append("checksum", checksum.trim());
    }
    try {
      const res = await uploadUpgradePackage(fd);
      setProgress(100);
      // 后端 message 已区分「比对过 / 未提供摘要」，前端只补上可执行的那一步：
      // 没校验过时把实际摘要摆出来，让用户能自己去发布页比对
      if (res?.verified) {
        message.success(
          `${res?.message || "升级包已上传"}；可点击「立即重启」使新版本生效`,
        );
      } else {
        message.warning(
          `${res?.message || "升级包已上传"}；实际 SHA256：${res?.sha256 || ""}`,
          8,
        );
      }
      setFile(null);
      setChecksum("");
    } catch (err) {
      message.error(reportError(err, "升级失败"));
    } finally {
      setUploading(false);
    }
  }, [file, checksum]);

  return {
    info,
    checking,
    channel,
    changing,
    file,
    checksum,
    progress,
    uploading,
    setFile,
    setChecksum,
    check,
    changeChannel,
    refreshSilently,
    upload,
  };
}
