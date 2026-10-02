/**
 * 访问白名单
 *
 * 开启后仅白名单内的访问 URL（域名 / 主机名 / IP）与回环地址
 * （127.0.0.1、::1、localhost）可以访问面板；
 * 直接用服务器公网 IP / 局域网 IP 访问一律返回 403。
 *
 * 条目书写规则：
 *  - 可直接粘贴完整 URL（https://gopanel.xx.com:12395/admin），后端自动
 *    去掉协议 / 端口 / 路径并转小写
 *  - 支持 *. 前缀通配子域（*.xx.com 匹配 a.xx.com，不含 xx.com 本身）
 *  - 回环地址无需加入白名单，恒放行（防止域名配置有误时无法进入后台修正）
 */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Form,
  Select,
  Space,
  Switch,
  message,
} from "antd";
import PageTitle from "@/components/PageTitle";
import { getHostAllowlist, saveHostAllowlist } from "@/api/host_allowlist";
import { reportError } from "@/utils/error";

export default function ManagerHostAllowlist() {
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [enabled, setEnabled] = useState(false);
  const [hosts, setHosts] = useState<string[]>([]);

  const load = async () => {
    setLoading(true);
    try {
      const res = await getHostAllowlist();
      setEnabled(res.enabled);
      setHosts(res.hosts || []);
    } catch (err) {
      message.error(reportError(err, "加载白名单失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const handleSave = async () => {
    if (enabled && hosts.length === 0) {
      message.warning(
        "启用白名单前请至少添加一个访问域名，否则除回环地址外将全部拒绝访问",
      );
      return;
    }
    setSaving(true);
    try {
      const res = await saveHostAllowlist({ enabled, hosts });
      setEnabled(res.enabled);
      setHosts(res.hosts || []);
      message.success(res.enabled ? "访问白名单已开启" : "访问白名单已关闭");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div>
      <PageTitle
        title="访问白名单"
        subTitle="仅允许白名单域名与回环地址访问面板"
      />
      <Card style={{ marginBottom: 16 }}>
        <Alert
          type={enabled ? "success" : "warning"}
          showIcon
          message={
            enabled
              ? "访问白名单已开启：仅白名单域名与回环地址可访问"
              : "访问白名单未开启：任意来源均可访问面板"
          }
          description={
            enabled
              ? "直接使用服务器 IP 访问将被拒绝（返回 403）。127.0.0.1 / localhost / ::1 恒放行，域名配置有误时仍可经本机回环进入后台修正。"
              : "开启后建议立即通过域名访问验证，确认无误再关闭其他来源。"
          }
        />
      </Card>
      <Card loading={loading}>
        <Form layout="vertical" style={{ maxWidth: 640 }}>
          <Form.Item
            label="启用访问白名单"
            extra="开启后仅白名单内访问 URL 可访问面板"
          >
            <Switch
              checked={enabled}
              onChange={setEnabled}
              checkedChildren="已开启"
              unCheckedChildren="已关闭"
            />
          </Form.Item>
          <Form.Item
            label="白名单访问 URL"
            extra="支持域名（gopanel.xx.com）、完整 URL（https://gopanel.xx.com:12395/admin，自动归一化）与子域通配（*.xx.com）；逐项输入后回车确认"
          >
            <Select
              mode="tags"
              value={hosts}
              onChange={setHosts}
              placeholder="输入访问域名后回车，例如 gopanel.xx.com"
              open={false}
              suffixIcon={null}
              tokenSeparators={[",", "，", "\n"]}
              style={{ width: "100%" }}
            />
          </Form.Item>
          <Space>
            <Button type="primary" loading={saving} onClick={handleSave}>
              保存
            </Button>
            <Button onClick={() => load()}>刷新</Button>
          </Space>
        </Form>
      </Card>
    </div>
  );
}
