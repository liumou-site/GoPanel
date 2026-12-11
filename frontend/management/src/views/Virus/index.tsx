/**
 * 病毒扫描（ClamAV）
 *
 * 面板侧只做「引擎接入 + 任务编排 + 结果留存」：引擎由应用商店的 ClamAV
 * 容器（或宿主机 clamd）提供，扫描走任务中心，命中可隔离、可还原。
 * 页面上明确提示检出边界：ClamAV 擅长已知病毒 / 木马 / 挖矿样本，对免杀
 * WebShell 的检出率有限，不能替代 WAF 与主机安全加固。
 */
import { useCallback, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Col,
  Input,
  Row,
  Statistic,
  Switch,
  Tabs,
  Tag,
  Upload,
  message,
} from "antd";
import { InboxOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import { useVirus } from "@/hooks/useVirus";
import { formatBytes, formatDateTime } from "@/utils/format";
import FindingsTab from "./FindingsTab";
import QuarantineTab from "./QuarantineTab";
import ScansTab from "./ScansTab";
import SettingsTab from "./SettingsTab";

export default function ManagerVirus() {
  const virus = useVirus();
  const engine = virus.status?.engine;
  const [path, setPath] = useState("/www");
  const [quarantine, setQuarantine] = useState(true);

  const startScan = useCallback(async () => {
    if (!path.trim()) {
      message.warning("请填写要扫描的绝对路径");
      return;
    }
    const res = await virus.scan(path.trim(), quarantine ? "on" : "off");
    if (res) {
      await virus.load();
    }
  }, [path, quarantine, virus]);

  const defsStale = engine?.signature_stale;
  const online = engine?.online;

  return (
    <div>
      <PageTitle
        title="病毒扫描"
        subTitle="ClamAV 引擎：目录扫描、上传即时检测与隔离区"
      />

      <Alert
        type={online ? "success" : "warning"}
        showIcon
        style={{ marginBottom: 12 }}
        title={
          online
            ? "ClamAV 引擎在线，上传扫描按设置生效"
            : engine?.installed
              ? "已检测到 ClamAV，但 clamd 未应答，请确认应用已启动"
              : "未检测到 ClamAV：可在应用商店安装 ClamAV 应用，或在宿主机安装 clamd"
        }
        description={
          online
            ? `引擎 ${engine?.version || "-"}；病毒库 ${engine?.signature_date || "未知"}。ClamAV 对已知病毒 / 木马 / 挖矿样本有效，对免杀 WebShell 检出率有限，不能替代 WAF 与主机加固。`
            : engine?.error ||
              "安装 ClamAV 应用后回到本页刷新即可自动识别（无需手工填地址）。"
        }
      />

      <Row gutter={12} style={{ marginBottom: 12 }}>
        <Col span={6}>
          <Card size="small">
            <Statistic
              title="引擎"
              value={online ? "在线" : engine?.installed ? "离线" : "未安装"}
              styles={{ content: { fontSize: 18 } }}
              prefix={
                online ? (
                  <Tag color="green">clamd</Tag>
                ) : (
                  <Tag color="default">未就绪</Tag>
                )
              }
            />
            <div style={{ color: "var(--text-2)", fontSize: 12, marginTop: 4 }}>
              {engine?.address || "-"}
              {engine?.container ? `（容器 ${engine.container}）` : ""}
            </div>
          </Card>
        </Col>
        <Col span={6}>
          <Card size="small">
            <Statistic
              title="病毒库"
              value={engine?.signature_version || "-"}
              styles={{ content: { fontSize: 18 } }}
              prefix={
                defsStale ? (
                  <Tag color="orange">已过期</Tag>
                ) : (
                  <Tag color="blue">{engine?.signature_age_days ?? 0} 天前</Tag>
                )
              }
            />
            <div style={{ color: "var(--text-2)", fontSize: 12, marginTop: 4 }}>
              {formatBytes(engine?.defs_size || 0)} ·{" "}
              {engine?.signature_date || "-"}
            </div>
          </Card>
        </Col>
        <Col span={6}>
          <Card size="small">
            <Statistic
              title="扫描记录"
              value={virus.status?.scan_count ?? 0}
              styles={{ content: { fontSize: 18 } }}
              prefix={<Tag color="purple">累计</Tag>}
            />
            <div style={{ color: "var(--text-2)", fontSize: 12, marginTop: 4 }}>
              今日 {virus.status?.today_scan_count ?? 0} 次 · 命中{" "}
              {virus.status?.infected_total ?? 0}
            </div>
          </Card>
        </Col>
        <Col span={6}>
          <Card size="small">
            <Statistic
              title="隔离区"
              value={virus.status?.quarantine_count ?? 0}
              styles={{ content: { fontSize: 18 } }}
              prefix={<Tag color="red">待处理</Tag>}
            />
            <div style={{ color: "var(--text-2)", fontSize: 12, marginTop: 4 }}>
              {virus.status?.last_scan_at
                ? `最近扫描 ${formatDateTime(virus.status.last_scan_at)}`
                : "尚无扫描记录"}
            </div>
          </Card>
        </Col>
      </Row>

      <Card size="small" title="快速扫描" style={{ marginBottom: 12 }}>
        <Row gutter={12} align="middle">
          <Col flex="auto">
            <Input
              value={path}
              onChange={(e) => setPath(e.target.value)}
              placeholder="要扫描的绝对路径，例如 /www 或 /opt/gopanel/data"
              allowClear
            />
          </Col>
          <Col>
            <span
              style={{ marginRight: 8, color: "var(--text-2)", fontSize: 12 }}
            >
              命中隔离
            </span>
            <Switch checked={quarantine} onChange={setQuarantine} />
          </Col>
          <Col>
            <Button
              type="primary"
              danger
              loading={virus.acting}
              onClick={() => void startScan()}
              disabled={!online}
            >
              开始扫描
            </Button>
          </Col>
        </Row>
        <div style={{ color: "var(--text-2)", fontSize: 12, marginTop: 8 }}>
          扫描在任务中心后台执行（进度 / 日志 / 取消都在任务详情里）；单文件超过{" "}
          {virus.settings?.max_file_mb ?? 20} MB 会跳过。扫描会占用磁盘 IO，
          建议避开业务高峰。
        </div>
        <div
          style={{ marginTop: 12, display: "flex", gap: 8, flexWrap: "wrap" }}
        >
          <Button
            loading={virus.acting}
            onClick={() => void virus.updateDefs().then(() => virus.load())}
            disabled={!engine?.installed}
          >
            更新病毒库
          </Button>
          <Upload
            accept=".cvd,.cld"
            showUploadList={false}
            beforeUpload={(file) => {
              void virus.uploadDefs(file).then((ok) => {
                if (ok) {
                  void virus.load();
                }
              });
              return false;
            }}
          >
            <Button icon={<InboxOutlined />} loading={virus.acting}>
              导入离线病毒库
            </Button>
          </Upload>
          <span
            style={{
              alignSelf: "center",
              color: "var(--text-2)",
              fontSize: 12,
            }}
          >
            内网无法访问 database.clamav.net 时，用离线 .cvd / .cld 导入
          </span>
        </div>
      </Card>

      <Card size="small">
        <Tabs
          items={[
            {
              key: "scans",
              label: "扫描记录",
              children: <ScansTab virus={virus} />,
            },
            {
              key: "findings",
              label: "命中记录",
              children: <FindingsTab virus={virus} />,
            },
            {
              key: "quarantine",
              label: "隔离区",
              children: <QuarantineTab virus={virus} />,
            },
            {
              key: "settings",
              label: "扫描设置",
              children: <SettingsTab virus={virus} />,
            },
          ]}
        />
      </Card>
    </div>
  );
}
