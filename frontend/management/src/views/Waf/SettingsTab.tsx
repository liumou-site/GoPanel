/** WAF 全局设置：开关 / 模式 / CRS / 审计 / 请求体 + 引擎与规则集安装 */

import {
  Alert,
  Button,
  Descriptions,
  Divider,
  Radio,
  Space,
  Switch,
} from "antd";
import { useCallback } from "react";
import type { useWaf as UseWafType } from "@/hooks/useWaf";

type WafHook = ReturnType<typeof UseWafType>;

export default function SettingsTab({ waf }: { waf: WafHook }) {
  const s = waf.settings;

  const set = useCallback(
    (patch: Parameters<typeof waf.saveSettings>[0]) => {
      void waf.saveSettings(patch);
    },
    [waf],
  );

  return (
    <div>
      {waf.status && !waf.status.engine_installed && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          message="coraza-nginx 引擎未安装"
          description={
            waf.status.run_mode === "docker"
              ? `当前 Web 服务以容器运行（${waf.status.container || "未知容器"}）。引擎模块由镜像提供：请使用制品库专用镜像 docker.cnb.cool/liumou_site/docker/nginx（构建期已编译并加载 coraza 模块），并确保商店应用把面板 data/waf 目录挂载到容器 /waf。`
              : "站点级 WAF 指令需引擎加载后才生效；点击下方「安装 WAF 引擎」在本机 nginx/openresty 上编译并加载模块（Linux 原生部署）。"
          }
        />
      )}
      {waf.status && waf.status.engine_installed && waf.status.server_kind && (
        <Alert
          type="success"
          showIcon
          style={{ marginBottom: 12 }}
          message={`引擎已加载（${waf.status.server_kind}）`}
          description={
            waf.status.run_mode === "docker"
              ? `运行形态：容器（${waf.status.container || "-"}）；规则文件引用容器内 /waf（面板 data/waf 的挂载点）。`
              : undefined
          }
        />
      )}
      <Descriptions column={1} size="small" labelStyle={{ width: 180 }}>
        <Descriptions.Item label="全局开关">
          <Switch
            checked={s?.enabled === "on"}
            loading={waf.acting}
            onChange={(v) => set({ enabled: v ? "on" : "off" })}
          />
        </Descriptions.Item>
        <Descriptions.Item label="防护模式">
          <Radio.Group
            disabled={s?.enabled !== "on"}
            value={s?.mode ?? "detect"}
            onChange={(e) => set({ mode: e.target.value })}
          >
            <Radio value="detect">检测（记录不拦截）</Radio>
            <Radio value="block">拦截（命中即阻断）</Radio>
          </Radio.Group>
        </Descriptions.Item>
        <Descriptions.Item label="OWASP CRS 规则集">
          <Switch
            checked={s?.crs_enabled === "on"}
            loading={waf.acting}
            onChange={(v) => set({ crs_enabled: v ? "on" : "off" })}
          />
          <span style={{ color: "var(--text-2)", marginLeft: 8, fontSize: 12 }}>
            SQLi / XSS / RCE / LFI 等通用攻击规则
          </span>
        </Descriptions.Item>
        <Descriptions.Item label="请求体检查">
          <Switch
            checked={s?.request_body_access === "on"}
            loading={waf.acting}
            onChange={(v) => set({ request_body_access: v ? "on" : "off" })}
          />
          <span style={{ color: "var(--text-2)", marginLeft: 8, fontSize: 12 }}>
            POST 表单 / JSON 内容参与规则匹配
          </span>
        </Descriptions.Item>
        <Descriptions.Item label="审计日志">
          <Switch
            checked={s?.audit_enabled === "on"}
            loading={waf.acting}
            onChange={(v) => set({ audit_enabled: v ? "on" : "off" })}
          />
          <span style={{ color: "var(--text-2)", marginLeft: 8, fontSize: 12 }}>
            命中请求写入 data/waf/audit，可在「审计日志」页查看
          </span>
        </Descriptions.Item>
      </Descriptions>
      <Divider />
      <Space>
        <Button
          type="primary"
          loading={waf.acting}
          onClick={() => void waf.apply()}
        >
          应用配置
        </Button>
        <Button loading={waf.acting} onClick={() => void waf.installEngine()}>
          安装 WAF 引擎
        </Button>
        <Button loading={waf.acting} onClick={() => void waf.installCrs()}>
          {waf.status?.crs_installed ? "更新 OWASP CRS" : "安装 OWASP CRS"}
        </Button>
      </Space>
      <div style={{ color: "var(--text-2)", fontSize: 12, marginTop: 8 }}>
        「应用配置」生成规则文件并校验重载 Web
        服务；引擎安装后首次生效需应用一次。容器模式下「安装 WAF
        引擎」只做模块识别与镜像引导（模块由镜像提供，面板不注入 .so）。
      </div>
    </div>
  );
}
