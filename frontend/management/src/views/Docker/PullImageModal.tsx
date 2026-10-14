/**
 * Docker 镜像拉取弹窗：填写镜像引用 → 创建后台拉取任务
 *
 * 拉取耗时不可预期（大镜像 + 国内网络），同步拉必然撞前端 15 秒超时，
 * 因此这里只负责「创建任务」并立即把 task_id 交给上层弹进度弹窗：
 * 逐层进度走任务日志文件，关掉弹窗也能在「任务中心」看。
 *
 * 拉取走面板的镜像站（系统设置 → 镜像站）：配置了镜像站时实际请求
 * <镜像站>/library/nginx:1.27，落地后自动改回 nginx:1.27 并清掉临时标签。
 */
import { useState } from "react";
import { Alert, Input, Modal, Typography, message } from "antd";
import { pullDockerImage } from "@/api/docker";
import { reportError } from "@/utils/error";
import "./docker.css";

/** 常见示例，点击即填入输入框 */
const SAMPLES = ["nginx:1.27", "alpine:3.20", "redis:7-alpine"];

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  onCancel: () => void; /** 取消/关闭回调（必填） */
  /** 拉取任务创建回调（由上层弹出进度弹窗，必填） */
  onTaskCreated: (taskId: string, title: string) => void;
}

export default function PullImageModal({
  open,
  onCancel,
  onTaskCreated,
}: Props) {
  const [image, setImage] = useState("");
  const [pulling, setPulling] = useState(false);

  /** 关闭弹窗时清空上一次输入 */
  const resetAndClose = () => {
    setImage("");
    onCancel();
  };

  const submit = async () => {
    const ref = image.trim();
    if (!ref) {
      message.warning("请填写要拉取的镜像引用");
      return;
    }
    setPulling(true);
    try {
      const { task_id } = await pullDockerImage(ref);
      onTaskCreated(task_id, `拉取镜像：${ref}`);
      resetAndClose();
    } catch (err) {
      message.error(reportError(err, "创建拉取任务失败"));
    } finally {
      setPulling(false);
    }
  };

  return (
    <Modal
      title="拉取镜像"
      open={open}
      onCancel={() => {
        if (!pulling) {
          resetAndClose();
        }
      }}
      onOk={submit}
      okText="开始拉取"
      cancelText="取消"
      okButtonProps={{ disabled: !image.trim(), loading: pulling }}
      maskClosable={!pulling}
    >
      <Input
        placeholder="如 nginx:1.27、bitnami/redis:7"
        value={image}
        onChange={(e) => setImage(e.target.value)}
        onPressEnter={submit}
        allowClear
        autoFocus
      />
      <div className="docker-pull-samples">
        {SAMPLES.map((s) => (
          <Typography.Link key={s} onClick={() => setImage(s)}>
            {s}
          </Typography.Link>
        ))}
      </div>
      <Alert
        type="info"
        showIcon
        message="拉取在后台执行，逐层进度实时可见"
        description="已配置镜像站（系统设置 → 镜像站）时自动经其加速，拉取完成后会改回正式引用并清理临时标签；本地已有该镜像时按增量拉取。"
      />
    </Modal>
  );
}
