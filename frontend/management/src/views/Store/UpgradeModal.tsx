/** 一键更新对话框：打开即拉预览（当前实际版本 → 目标 tag、发布时间、发布通道、
 *  发布说明），确认后创建后台更新任务并展示实时进度。
 *
 *  更新保留安装时确定的全部自定义参数（应用选项 / .env / 挂载路径 / 端口 /
 *  数据库关联 / AI 绑定），只替换主程序：docker 先拉取当前引用镜像，拉取成功
 *  后才写入配置并重建容器；binary 先下载并替换可执行文件，成功后写配置并按原
 *  运行状态重启。下载或拉取镜像失败时不会改动现有应用服务与配置。二进制提交
 *  时带上预览到的目标 tag，Docker 不传 tag（更新判定只看镜像摘要）。 */
import { useEffect, useState } from "react";
import { Alert, Modal, Typography, message } from "antd";
import {
  getStoreUpgradePreview,
  upgradeStoreInstalled,
} from "@/api/storeInstalled";
import TaskProgress from "@/components/TaskProgress";
import type {
  StoreInstalledItem,
  StoreUpgradePreview,
} from "@/types/store/response";
import { reportError, taskFailureMessage } from "@/utils/error";
import UpgradeVersionSummary from "./UpgradeVersionSummary";
import { isImageUpgrade } from "./storeUpgradeText";

const { Paragraph, Text } = Typography;

interface UpgradeModalProps {
  open: boolean;
  record: StoreInstalledItem | null;
  onClose: () => void;
  /** 更新成功后回调（刷新列表与统计） */
  onSuccess: () => void;
}

export default function UpgradeModal({
  open,
  record,
  onClose,
  onSuccess,
}: UpgradeModalProps) {
  /** 后台更新任务 ID：创建后进入进度轮询 */
  const [taskId, setTaskId] = useState("");
  const [submitting, setSubmitting] = useState(false);
  /** 更新预览（null=未取到，降级为原文案） */
  const [preview, setPreview] = useState<StoreUpgradePreview | null>(null);
  const [loadingPreview, setLoadingPreview] = useState(false);
  const recordId = record?.id;

  // 每次打开/切换应用都重新拉预览，并清掉上一次的任务进度
  useEffect(() => {
    setTaskId("");
    setSubmitting(false);
    setPreview(null);
    if (!open || !recordId) {
      return;
    }
    let alive = true;
    setLoadingPreview(true);
    getStoreUpgradePreview(recordId)
      .then((res) => {
        if (alive) setPreview(res);
      })
      .catch(() => {
        // 预览是增强信息：取不到就回退「平台最新版本」，不影响更新
        if (alive) setPreview(null);
      })
      .finally(() => {
        if (alive) setLoadingPreview(false);
      });
    return () => {
      alive = false;
    };
  }, [open, recordId]);

  const start = async () => {
    if (!record) {
      return;
    }
    setSubmitting(true);
    try {
      // 二进制应用带上预览到的 tag；Docker 更新按镜像摘要执行，不传版本 tag
      const version = isImageUpgrade(preview)
        ? undefined
        : preview?.target_tag || undefined;
      const res = await upgradeStoreInstalled(record.id, version);
      setTaskId(res.task_id);
    } catch (err) {
      message.error(reportError(err, "创建更新任务失败"));
    } finally {
      setSubmitting(false);
    }
  };

  const currentType = preview?.type || record?.type;
  const binary = currentType === "binary" || currentType === "package";
  return (
    <Modal
      open={open}
      width={720}
      title={record ? `更新 ${record.app_name || record.ident}` : "更新应用"}
      okText="开始更新"
      cancelText="取消"
      confirmLoading={submitting}
      // 任务已创建后只保留进度区（终止入口在进度组件里）
      footer={taskId ? null : undefined}
      onOk={start}
      onCancel={onClose}
    >
      {taskId ? (
        <TaskProgress
          taskId={taskId}
          subject="更新"
          onSuccess={() => {
            message.success("更新完成，应用已切换到新版本");
            onSuccess();
            onClose();
          }}
          onFail={(task) => message.error(taskFailureMessage(task))}
        />
      ) : (
        <>
          <Alert
            type="info"
            showIcon
            title="更新会保留你已配置的参数，下载或拉取失败不影响现有服务"
            description="应用选项、.env 变量、挂载路径、端口、数据库关联与 AI 绑定均沿用当前安装，只替换主程序；下载新归档或拉取镜像失败时，现有应用配置、容器 / 服务与运行状态保持不变。"
            style={{ marginBottom: 16 }}
          />
          <UpgradeVersionSummary
            preview={preview}
            fallbackVersion={record?.version || ""}
            fallbackTarget={binary ? "平台最新版本" : "最新镜像"}
            loading={loadingPreview}
          />
          {preview && !preview.has_update ? (
            <Paragraph type="secondary">
              {isImageUpgrade(preview)
                ? "未检测到镜像更新：远端镜像与本地摘要一致。"
                : "未检测到新版本：继续更新会按平台当前最新版本重装主程序。"}
            </Paragraph>
          ) : null}
          <Paragraph style={{ marginBottom: 0 }}>
            <Text strong>执行方式：</Text>
            {binary
              ? "先下载新归档，成功后再替换可执行文件、写入配置并按原运行状态重启（下载失败不做任何改动）"
              : "先拉取镜像，拉取成功后才落盘配置、准备网络并重建容器（拉取失败不做任何改动）"}
          </Paragraph>
        </>
      )}
    </Modal>
  );
}
