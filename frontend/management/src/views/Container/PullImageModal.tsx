/**
 * Docker 镜像拉取弹窗：填写镜像引用 → 选择本次拉取的镜像源 → 创建后台任务
 *
 * 拉取耗时不可预期（大镜像 + 国内网络），同步拉必然撞前端 15 秒超时，
 * 因此这里只负责「创建任务」并立即把 task_id 交给上层弹进度弹窗：
 * 逐层进度走任务日志文件，关掉弹窗也能在「任务中心」看。
 *
 * 镜像源单选（别名拉取一次只能经一个站，拉完自动改回正式引用并清临时标签）。
 * 默认跟随面板镜像池（容器管理 → 镜像加速：并行竞速 / 串行兜底，取不到站点时直连）；
 * 显式指定时三种来源**各自独立列表**，不混在一个下拉里：
 *   · 面板镜像池：容器管理 → 镜像加速（面板加速镜像池，可含多个自动站点）
 *   · 系统镜像站：daemon.json registry-mirrors（系统加速，多条）
 *   · 外部接口：status.anye.xyz 社区维护的在线可用加速源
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
import { pullDockerImage } from "@/api/container";
import { getDockerMirrorSources } from "@/api/container_daemon";
import type { DockerMirrorSourcesView } from "@/types/container/daemon";
import { reportError } from "@/utils/error";
import "./container.css";

/** 常见示例，点击即填入输入框 */
const SAMPLES = ["nginx:1.27", "alpine:3.20", "redis:7-alpine"];

/** 镜像源模式：空串=默认（跟随系统设置），其余为三种独立来源 */
type SourceMode = "" | "panel" | "system" | "external";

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
  const [mode, setMode] = useState<SourceMode>("");
  const [mirror, setMirror] = useState("");
  const [sources, setSources] = useState<DockerMirrorSourcesView | null>(null);
  const [sourcesFailed, setSourcesFailed] = useState(false);
  const [pulling, setPulling] = useState(false);

  // 弹窗打开时拉一次数据：面板镜像站 + 系统镜像站列表 + 外部接口列表；
  // 失败不阻塞（默认模式仍可拉取），但要显式标出「获取失败」并提供重试——
  // 静默置空会让三类来源看起来「都没有数据」，与真实配置不符
  const loadSources = () => {
    getDockerMirrorSources()
      .then((data) => {
        setSources(data);
        setSourcesFailed(false);
      })
      .catch(() => {
        setSources(null);
        setSourcesFailed(true);
      });
  };
  useEffect(() => {
    if (!open) return;
    loadSources();
  }, [open]);

  /** 面板镜像池（容器管理 → 镜像加速；未手动配置时为自动挑选的在线免登录站点） */
  const panelMirrors = useMemo(
    () => sources?.panel_mirrors?.filter(Boolean) ?? [],
    [sources],
  );

  /** 面板镜像站列表（镜像池逐项可选；为空表示暂无可用站点） */
  const panelOptions = useMemo(
    () => panelMirrors.map((url) => ({ value: url, label: url })),
    [panelMirrors],
  );

  /** 系统镜像站列表（daemon.json registry-mirrors） */
  const systemOptions = useMemo(
    () =>
      (sources?.system_mirrors || [])
        .filter(Boolean)
        .map((u) => ({ value: u, label: u })),
    [sources],
  );

  /** 外部接口列表（status.anye.xyz，可选且有地址的站；离线标注在名称里） */
  const externalOptions = useMemo(
    () =>
      (sources?.items || [])
        .filter((it) => it.url && it.selectable !== false)
        .map((it) => ({
          value: it.url,
          label: `${it.name}（${it.url}）${it.status && it.status !== "online" ? ` · ${it.status}` : ""}`,
        })),
    [sources],
  );

  /** 当前模式对应的列表 */
  const optionsOf = (m: SourceMode) =>
    m === "panel"
      ? panelOptions
      : m === "system"
        ? systemOptions
        : m === "external"
          ? externalOptions
          : [];

  const pickMode = (m: SourceMode) => {
    setMode(m);
    // 切换来源时预选各自列表的首项，避免提交空值
    const first = optionsOf(m)[0]?.value;
    setMirror(first ? String(first) : "");
  };

  /** 关闭弹窗时清空上一次输入 */
  const resetAndClose = () => {
    setImage("");
    setMode("");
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
    if (mode !== "") {
      const picked = mirror.trim();
      // 两种形态都合法：完整 http(s) URL（外部接口 / registry-mirrors）与
      // 裸主机[:端口]（面板镜像站存储形态）
      const isUrl = /^https?:\/\/.+/.test(picked);
      const isHost =
        /^[A-Za-z0-9][A-Za-z0-9.-]*(:\d+)?$/.test(picked) &&
        /[.:]/.test(picked);
      if (!isUrl && !isHost) {
        message.warning("该来源下没有可选的加速地址，请改用默认或换个来源");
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

  /** 单个来源的单选项（列表为空时置灰并说明原因） */
  const sourceRadio = (
    m: "panel" | "system" | "external",
    label: string,
    emptyHint: string,
  ) => {
    const disabled = optionsOf(m).length === 0;
    const hint = sourcesFailed ? "获取失败" : emptyHint;
    return (
      <Radio value={m} disabled={disabled}>
        {label}
        <Typography.Text
          type="secondary"
          style={{ fontSize: 12, marginLeft: 4 }}
        >
          {disabled ? `（${hint}）` : `（${optionsOf(m).length} 个可选）`}
        </Typography.Text>
      </Radio>
    );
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
      mask={{ closable: !pulling }}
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
        onChange={(e) => pickMode(e.target.value as SourceMode)}
        style={{ width: "100%" }}
      >
        <Space orientation="vertical" size={4}>
          <Radio value="">
            默认（跟随系统设置
            {panelMirrors.length
              ? `，镜像池：${panelMirrors.join("、")}${sources?.panel_mirror_auto ? "（自动在线免登录站点）" : ""}`
              : "，暂无可用加速站点，直连"}
            ）
          </Radio>
          {sourceRadio("panel", "从面板镜像站选择", "未配置")}
          {sourceRadio(
            "system",
            "从系统镜像站选择",
            "daemon.json 无 registry-mirrors",
          )}
          {sourceRadio("external", "从外部接口选择", "暂无在线可用源")}
        </Space>
      </Radio.Group>
      {sourcesFailed ? (
        <Typography.Paragraph
          type="warning"
          style={{ fontSize: 12, marginTop: 4 }}
        >
          加速源数据获取失败（面板 / 系统 / 外部接口列表不可用），可
          <Typography.Link onClick={loadSources}> 重试</Typography.Link>
          ；默认模式不受影响
        </Typography.Paragraph>
      ) : null}
      {mode !== "" ? (
        <Select
          style={{ width: "100%", marginTop: 8 }}
          value={mirror || undefined}
          onChange={setMirror}
          placeholder="选择加速地址"
          showSearch={{ optionFilterProp: "label" }}
          options={optionsOf(mode)}
        />
      ) : null}
      <Alert
        type="info"
        showIcon
        style={{ marginTop: 12 }}
        title="拉取在后台执行，逐层进度与引擎原始输出实时可见"
        description="经加速源拉取时实际请求 <加速源>/library/nginx:1.27，成功后按引擎返回改写为正式引用并清理临时标签；本地已有该镜像时按增量拉取。成功与否以进度弹窗里的引擎原始输出为准。"
      />
    </Modal>
  );
}
