/**
 * Docker 镜像拉取弹窗：填写镜像引用 → 选择本次拉取的镜像源 → 创建后台任务
 *
 * 拉取耗时不可预期（大镜像 + 国内网络），同步拉必然撞前端 15 秒超时，
 * 因此这里只负责「创建任务」并立即把 task_id 交给上层弹进度弹窗：
 * 逐层进度走任务日志文件，关掉弹窗也能在「任务中心」看。
 *
 * 镜像源三选一（单选——别名拉取一次只能经一个站，拉完改回正式引用并清临时标签）：
 *   · 跟随系统设置（默认，行为同「系统设置 → 镜像站」）
 *   · 直连（本次不用任何加速）
 *   · 指定加速源：下拉可选「系统镜像加速列表（daemon.json）」或
 *     「在线可用加速源（status.anye.xyz）」里的站，也可手填自定义地址
 */
import { useEffect, useMemo, useState } from "react";
import {
  Alert,
  Input,
  Modal,
  Radio,
  Select,
  Space,
  Typography,
  message,
} from "antd";
import { pullDockerImage } from "@/api/docker";
import { getDockerMirrorSources } from "@/api/docker_daemon";
import type { DockerMirrorSourcesView } from "@/types/docker/daemon";
import { reportError } from "@/utils/error";
import "./docker.css";

/** 常见示例，点击即填入输入框 */
const SAMPLES = ["nginx:1.27", "alpine:3.20", "redis:7-alpine"];

/** 镜像源模式 */
type SourceMode = "follow" | "direct" | "pick";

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
  const [mode, setMode] = useState<SourceMode>("follow");
  /** 指定加速源时的地址：下拉选择或手填共用这一个值 */
  const [mirror, setMirror] = useState("");
  const [sources, setSources] = useState<DockerMirrorSourcesView | null>(null);
  const [pulling, setPulling] = useState(false);

  // 弹窗打开时拉一次加速源（系统列表 + anye 在线列表 + 面板当前镜像站）；
  // 失败不阻塞：仍可「跟随系统 / 直连 / 手填自定义」
  useEffect(() => {
    if (!open) return;
    getDockerMirrorSources()
      .then(setSources)
      .catch(() => setSources(null));
  }, [open]);

  /** 分组下拉：系统加速列表 + anye 在线列表（空组不出现） */
  const groupedOptions = useMemo(() => {
    if (!sources) return [];
    const groups = [];
    const system = (sources.system_mirrors || []).filter(Boolean);
    if (system.length > 0) {
      groups.push({
        label: "系统镜像加速（daemon.json）",
        options: system.map((u) => ({ value: u, label: u })),
      });
    }
    const online = (sources.items || []).filter(
      (it) => it.selectable && it.status === "online" && it.url,
    );
    if (online.length > 0) {
      groups.push({
        label: "在线可用加速源（status.anye.xyz）",
        options: online.map((it) => ({
          value: it.url,
          label: `${it.name}（${it.url}）`,
        })),
      });
    }
    return groups;
  }, [sources]);

  /** 关闭弹窗时清空上一次输入 */
  const resetAndClose = () => {
    setImage("");
    setMode("follow");
    setMirror("");
    onCancel();
  };

  const submit = async () => {
    const ref = image.trim();
    if (!ref) {
      message.warning("请填写要拉取的镜像引用");
      return;
    }
    let mirrorParam: string | undefined;
    if (mode === "direct") {
      mirrorParam = "none";
    } else if (mode === "pick") {
      const picked = mirror.trim();
      if (!/^https?:\/\/.+/.test(picked)) {
        message.warning(
          "请选择或填写镜像加速地址（形如 https://docker.1ms.run）",
        );
        return;
      }
      mirrorParam = picked;
    }
    setPulling(true);
    try {
      const { task_id } = await pullDockerImage(ref, mirrorParam);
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
      <Typography.Paragraph
        type="secondary"
        style={{ fontSize: 12, marginBottom: 4 }}
      >
        本次拉取的镜像源（单选：别名拉取一次只经一个站，拉完自动改回正式引用）
      </Typography.Paragraph>
      <Radio.Group
        value={mode}
        onChange={(e) => setMode(e.target.value as SourceMode)}
        style={{ width: "100%" }}
      >
        <Space direction="vertical" size={4}>
          <Radio value="follow">
            跟随系统设置
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {sources?.panel_mirror
                ? `（当前：${sources.panel_mirror}）`
                : "（未配置镜像站，直连）"}
            </Typography.Text>
          </Radio>
          <Radio value="direct">直连（本次不用加速）</Radio>
          <Radio value="pick">指定加速源（系统列表 / 在线可用 / 自定义）</Radio>
        </Space>
      </Radio.Group>
      {mode === "pick" ? (
        <Space
          direction="vertical"
          size={6}
          style={{ width: "100%", marginTop: 8 }}
        >
          {groupedOptions.length > 0 ? (
            <Select
              placeholder="从列表选择加速源（也可在下方手填）"
              style={{ width: "100%" }}
              value={mirror || undefined}
              onChange={setMirror}
              allowClear
              showSearch
              optionFilterProp="label"
              options={groupedOptions}
            />
          ) : (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              加速源列表获取失败，可直接在下方手填地址
            </Typography.Text>
          )}
          <Input
            addonBefore="镜像源"
            placeholder="https://docker.1ms.run"
            value={mirror}
            onChange={(e) => setMirror(e.target.value)}
          />
        </Space>
      ) : null}
      <Alert
        type="info"
        showIcon
        style={{ marginTop: 12 }}
        message="拉取在后台执行，逐层进度实时可见"
        description="经加速源拉取时实际请求 <加速源>/library/nginx:1.27，拉取完成后会改回正式引用并清理临时标签；本地已有该镜像时按增量拉取。"
      />
    </Modal>
  );
}
