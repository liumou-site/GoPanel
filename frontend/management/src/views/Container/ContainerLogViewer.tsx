/**
 * 容器 / 编排日志查看器（实时流）
 *
 * 能力对齐 1Panel 容器日志：获取模式（全部 / 24h / 4h / 1h / 10m）、末尾行数、
 * 实时追踪（follow）、时间戳显示、关键字过滤（本地）、下载（REST 全量）。
 * 追踪开启时自动滚动到底部，用户上滚即暂停跟随，滚回底部恢复。
 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Button, Checkbox, Input, Select, Tag, message } from "antd";
import { DownloadOutlined } from "@ant-design/icons";
import { getDockerComposeLogs } from "@/api/container_compose";
import { getDockerContainerLogs } from "@/api/container";
import { reportError } from "@/utils/error";
import { useLogStream, type LogStreamConfig } from "./useLogStream";

/** 获取模式选项（与后端 since 预设一致） */
const SINCE_OPTIONS = [
  { value: "all", label: "全部日志" },
  { value: "24h", label: "最近 24 小时" },
  { value: "4h", label: "最近 4 小时" },
  { value: "1h", label: "最近 1 小时" },
  { value: "10m", label: "最近 10 分钟" },
];

/** 末尾行数选项（0 = 全部） */
const TAIL_OPTIONS = [
  { value: 0, label: "行数：全部" },
  { value: 100, label: "100 行" },
  { value: 200, label: "200 行" },
  { value: 500, label: "500 行" },
  { value: 1000, label: "1000 行" },
];

const STATUS_TEXT: Record<string, { label: string; color: string }> = {
  idle: { label: "未连接", color: "default" },
  connecting: { label: "连接中", color: "processing" },
  streaming: { label: "实时追踪中", color: "success" },
  done: { label: "已结束", color: "default" },
  error: { label: "连接异常", color: "error" },
};

interface Props {
  type: "container" | "compose"; /** 日志类型 */
  target: string; /** 容器 ID/名称 或 编排项目名 */
  endpoint?: string; /** 编排项目所属引擎端点（type=compose 时路由用） */
  title?: string; /** 展示名（下载文件名用，缺省用 target） */
  defaultFollow?: boolean; /** 是否默认开启实时追踪 */
  height?: number; /** 日志区高度（px，默认 420） */
}

export default function ContainerLogViewer({
  type,
  target,
  endpoint,
  title,
  defaultFollow = true,
  height = 420,
}: Props) {
  const [since, setSince] = useState("all");
  const [tail, setTail] = useState(200);
  const [timestamps, setTimestamps] = useState(false);
  const [follow, setFollow] = useState(defaultFollow);
  const [keyword, setKeyword] = useState("");
  const [downloading, setDownloading] = useState(false);
  const boxRef = useRef<HTMLPreElement | null>(null);
  const atBottomRef = useRef(true);

  const config: LogStreamConfig = useMemo(
    () => ({
      type,
      container: target,
      compose: target,
      endpoint,
      tail,
      since,
      timestamps,
      follow,
    }),
    [type, target, endpoint, tail, since, timestamps, follow],
  );
  const { lines, status, error } = useLogStream(config);

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    if (!kw) return lines;
    return lines.filter((l) => l.data.toLowerCase().includes(kw));
  }, [lines, keyword]);

  // 追踪且用户在底部时，新日志到达自动滚到底；用户上滚即暂停跟随
  useEffect(() => {
    const box = boxRef.current;
    if (box && follow && atBottomRef.current) {
      box.scrollTop = box.scrollHeight;
    }
  }, [filtered, follow]);

  const onScroll = useCallback(() => {
    const box = boxRef.current;
    if (!box) return;
    atBottomRef.current =
      box.scrollHeight - box.scrollTop - box.clientHeight < 8;
  }, []);

  /** 下载日志：走 REST 全量拉取（当前筛选条件）保存为 .log 文件 */
  const download = async () => {
    setDownloading(true);
    try {
      const opts = { tail, since, timestamps };
      const res =
        type === "container"
          ? await getDockerContainerLogs(target, opts)
          : await getDockerComposeLogs(target, opts, endpoint);
      const blob = new Blob([res.logs || ""], {
        type: "text/plain;charset=utf-8",
      });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-");
      a.href = url;
      a.download = `${title || target}-${stamp}.log`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      message.error(reportError(e, "下载日志失败"));
    } finally {
      setDownloading(false);
    }
  };

  const state = STATUS_TEXT[status] ?? STATUS_TEXT.idle;

  return (
    <div>
      <div className="docker-log-toolbar">
        <Select
          size="small"
          value={since}
          onChange={setSince}
          options={SINCE_OPTIONS}
          style={{ width: 130 }}
        />
        <Select
          size="small"
          value={tail}
          onChange={setTail}
          options={TAIL_OPTIONS}
          style={{ width: 110 }}
        />
        <Checkbox
          checked={follow}
          onChange={(e) => setFollow(e.target.checked)}
        >
          追踪
        </Checkbox>
        <Checkbox
          checked={timestamps}
          onChange={(e) => setTimestamps(e.target.checked)}
        >
          时间戳
        </Checkbox>
        <Input
          size="small"
          allowClear
          placeholder="关键字过滤"
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          style={{ width: 160 }}
        />
        <Button
          size="small"
          icon={<DownloadOutlined />}
          loading={downloading}
          onClick={download}
        >
          下载
        </Button>
        <Tag color={state.color} style={{ marginRight: 0 }}>
          {state.label}
        </Tag>
      </div>
      {error && <div className="docker-log-error">{error}</div>}
      <pre
        ref={boxRef}
        className="docker-log-viewer docker-log-stream"
        style={{ maxHeight: height, height }}
        onScroll={onScroll}
      >
        {filtered.map((l, i) => (
          <div key={i} className="docker-log-line">
            {l.data}
          </div>
        ))}
        {filtered.length === 0 &&
          (status === "connecting"
            ? "正在连接日志流…"
            : status === "streaming"
              ? "已连接，暂无日志输出"
              : "暂无日志")}
      </pre>
    </div>
  );
}
