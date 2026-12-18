/**
 * 面板运行信息卡片：主程序（面板进程自身）的性能与运行数据。
 *
 * 与宿主机指标互补——宿主资源看整机，这里只看面板进程自己：
 * CPU 占用、内存（RSS / Go 堆）、goroutine / 线程、GC 统计、版本与运行时长。
 * 数据走 WS 实时流（默认 1 秒一帧；远程节点下 WS 被会话约束阻断时自动
 * 降级为 10 秒轮询）；选中节点时展示的是该节点面板进程的数据。
 */
import {
  Badge,
  Button,
  Card,
  Col,
  Row,
  Statistic,
  Tag,
  Typography,
} from "antd";
import { usePanelRuntimeStream } from "@/hooks/usePanelRuntimeStream";

/** 运行时长格式化：3天4小时 / 5小时12分 / 45秒 */
function formatUptime(sec: number): string {
  if (sec < 60) return `${sec} 秒`;
  const minutes = Math.floor(sec / 60);
  if (minutes < 60) return `${minutes} 分 ${sec % 60} 秒`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时 ${minutes % 60} 分`;
  return `${Math.floor(hours / 24)} 天 ${hours % 24} 小时`;
}

export default function PanelRuntimeCard() {
  const { info, status, degraded, error, reconnect } = usePanelRuntimeStream();
  const streaming = status === "streaming";

  return (
    <Card
      size="small"
      title="面板运行信息"
      extra={
        info ? (
          <span className="panel-runtime-extra">
            <Tag color="blue">v{info.version}</Tag>
            {info.package && info.package !== `free` ? (
              <Tag color="gold">{info.package}</Tag>
            ) : null}
            <Badge
              status={streaming ? "processing" : degraded ? "warning" : "error"}
              text={
                streaming
                  ? `实时推送 · PID ${info.pid}`
                  : degraded
                    ? `轮询刷新 · PID ${info.pid}`
                    : `连接失败 · PID ${info.pid}`
              }
            />
            {!streaming ? (
              <Button size="small" type="link" onClick={reconnect}>
                重连
              </Button>
            ) : null}
          </span>
        ) : null
      }
    >
      {info ? (
        <>
          <Row gutter={[16, 8]}>
            <Col xs={12} sm={8} md={6}>
              <Statistic
                title="CPU 占用"
                value={info.cpu_percent}
                precision={1}
                suffix="%"
              />
            </Col>
            <Col xs={12} sm={8} md={6}>
              <Statistic
                title="常驻内存"
                value={info.rss_mb}
                precision={1}
                suffix="MB"
              />
            </Col>
            <Col xs={12} sm={8} md={6}>
              <Statistic
                title="Go 堆"
                value={info.heap_alloc}
                precision={1}
                suffix={`/ ${info.heap_sys.toFixed(1)} MB`}
              />
            </Col>
            <Col xs={12} sm={8} md={6}>
              <Statistic
                title="goroutine"
                value={info.goroutines}
                suffix={`/ ${info.threads} 线程`}
              />
            </Col>
          </Row>
          <Row gutter={[16, 8]} style={{ marginTop: 8 }}>
            <Col xs={12} sm={8} md={6}>
              <Statistic
                title="运行时长"
                value={formatUptime(info.uptime_sec)}
                styles={{ content: { fontSize: 18 } }}
              />
            </Col>
            <Col xs={12} sm={8} md={6}>
              <Statistic title="GC 次数" value={info.gc_count} />
            </Col>
            <Col xs={12} sm={8} md={6}>
              <Statistic
                title="GC 累计暂停"
                value={info.gc_pause_ms}
                precision={1}
                suffix="ms"
              />
            </Col>
            <Col xs={12} sm={8} md={6}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {info.go_version} · {info.os}/{info.arch}
              </Typography.Text>
              <br />
              <Typography.Link
                style={{ fontSize: 12 }}
                href="https://docs.gopanel.liumou.site/#/docs/index"
                target="_blank"
                rel="noreferrer"
              >
                官网文档 docs.gopanel.liumou.site
              </Typography.Link>
            </Col>
          </Row>
        </>
      ) : (
        <Typography.Text type="secondary">{error || "连接中…"}</Typography.Text>
      )}
    </Card>
  );
}
