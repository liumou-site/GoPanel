/**
 * 系统设置 — 登录背景
 * 支持两种背景来源：面板本地上传（落盘 data/settings/login-bg/）与外链地址；
 * 保存后登录页通过公开接口 /api/auth/login-bg 读取并渲染，遮罩浓度控制表单可读性。
 */
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Popconfirm,
  Radio,
  Slider,
  Space,
  Switch,
  Typography,
  Upload,
} from "antd";
import type { UploadFile } from "antd";
import {
  DeleteOutlined,
  InboxOutlined,
  ReloadOutlined,
  SaveOutlined,
} from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  clearLoginBg,
  getLoginBgState,
  saveLoginBg,
  uploadLoginBg,
} from "@/api/login_bg";
import type { LoginBgState } from "@/types/manager/settings/login_bg";
import { reportError } from "@/utils/error";
import { formatBytes } from "@/utils/format";

interface LoginBgFormValues {
  enabled: boolean;
  source: "url" | "upload";
  url: string;
  mask: number;
}

export default function LoginBgTab() {
  const [form] = Form.useForm<LoginBgFormValues>();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [clearing, setClearing] = useState(false);
  const [fileList, setFileList] = useState<UploadFile[]>([]);
  const [state, setState] = useState<LoginBgState | null>(null);

  const applyState = useCallback(
    (res: LoginBgState) => {
      setState(res);
      form.setFieldsValue({
        enabled: !!res.settings.enabled,
        source: res.settings.source,
        url: res.settings.url || "",
        mask: res.settings.mask ?? 40,
      });
    },
    [form],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      applyState(await getLoginBgState());
    } catch (err) {
      message.error(reportError(err, "读取登录背景配置失败"));
    } finally {
      setLoading(false);
    }
  }, [applyState]);

  useEffect(() => {
    load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      applyState(
        await saveLoginBg({
          enabled: !!values.enabled,
          source: values.source,
          url: (values.url || "").trim(),
          mask: values.mask,
        }),
      );
      message.success("登录背景配置已保存");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [applyState, form]);

  const doUpload = useCallback(
    async (file: File) => {
      setUploading(true);
      try {
        const res = await uploadLoginBg(file);
        applyState(res.state);
        setFileList([
          { uid: file.name, name: res.upload.file_name || file.name },
        ]);
        message.success("图片已上传，保存后登录页生效");
      } catch (err) {
        message.error(reportError(err, "上传失败"));
      } finally {
        setUploading(false);
      }
    },
    [applyState],
  );

  const doClear = useCallback(async () => {
    setClearing(true);
    try {
      applyState(await clearLoginBg());
      setFileList([]);
      message.success("已清除登录背景");
    } catch (err) {
      message.error(reportError(err, "清除失败"));
    } finally {
      setClearing(false);
    }
  }, [applyState]);

  const source = Form.useWatch("source", form);
  const mask = Form.useWatch("mask", form);
  const previewURL = state?.effective_url || "";

  return (
    <Card loading={loading} title="登录背景">
      {(state?.warnings || []).map((warning) => (
        <Alert
          key={warning}
          type="warning"
          showIcon
          message={warning}
          style={{ marginBottom: 16 }}
        />
      ))}
      <Alert
        type={state?.settings.enabled ? "success" : "info"}
        showIcon
        style={{ marginBottom: 16 }}
        message={
          state?.settings.enabled
            ? "自定义背景已启用，登录页将使用下方图片"
            : "当前登录页使用内置渐变背景"
        }
        description="图片同时用于登录页与安全入口拦截页；外链图片需能从客户端浏览器访问（内网地址仅内网可见）"
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
        initialValues={{ enabled: false, source: "url", mask: 40 }}
      >
        <Form.Item
          label="启用登录背景"
          name="enabled"
          valuePropName="checked"
          tooltip="关闭后登录页回退内置渐变背景，已上传的图片仍保留"
        >
          <Switch />
        </Form.Item>
        <Form.Item label="背景来源" name="source">
          <Radio.Group>
            <Radio.Button value="url">图片 URL</Radio.Button>
            <Radio.Button value="upload">本地上传</Radio.Button>
          </Radio.Group>
        </Form.Item>
        {source === "url" ? (
          <Form.Item
            label="图片地址"
            name="url"
            tooltip="仅支持 http/https 或站内绝对路径（如 /logo.png）；相对路径会随登录页路由变化而失效"
          >
            <Input
              placeholder="https://example.com/background.jpg"
              allowClear
            />
          </Form.Item>
        ) : (
          <Form.Item label="背景图片">
            <Space direction="vertical" style={{ width: "100%" }}>
              <Upload.Dragger
                accept="image/png,image/jpeg,image/webp,image/gif,image/avif,image/bmp,image/svg+xml"
                maxCount={1}
                fileList={fileList}
                disabled={uploading}
                beforeUpload={(file) => {
                  // 交给后端做内容嗅探与体积校验，前端只负责把文件送过去
                  void doUpload(file as unknown as File);
                  return Upload.LIST_IGNORE;
                }}
                onRemove={() => {
                  setFileList([]);
                  return true;
                }}
              >
                <p className="ant-upload-drag-icon">
                  <InboxOutlined />
                </p>
                <p className="ant-upload-text">点击或拖拽图片到此处上传</p>
                <p className="ant-upload-hint">
                  支持 PNG / JPG / WebP / GIF / AVIF / BMP / SVG，单张不超过 8
                  MB；上传即切换为「本地上传」来源
                </p>
              </Upload.Dragger>
              {state?.file_name && (
                <Typography.Text type="secondary">
                  当前文件：{state.file_name}（{formatBytes(state.file_size)}）
                </Typography.Text>
              )}
            </Space>
          </Form.Item>
        )}
        <Form.Item
          label="遮罩浓度"
          name="mask"
          tooltip="叠加在背景图上的黑色蒙版浓度，越大表单文字越清晰、背景越暗"
        >
          <Slider
            min={0}
            max={100}
            step={5}
            marks={{ 0: "0", 50: "50", 100: "100" }}
          />
        </Form.Item>
        <Form.Item label="效果预览">
          <div
            style={{
              width: 260,
              height: 146,
              borderRadius: 8,
              border: "1px solid var(--glass-border)",
              overflow: "hidden",
              position: "relative",
              backgroundImage: previewURL
                ? `linear-gradient(rgba(0,0,0,${(mask ?? 0) / 100}), rgba(0,0,0,${(mask ?? 0) / 100})), url(${JSON.stringify(previewURL)})`
                : undefined,
              backgroundSize: "cover",
              backgroundPosition: "center",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <Typography.Text
              style={{
                color: previewURL ? "#fff" : "var(--text-2)",
                fontSize: 12,
              }}
            >
              {previewURL ? "登录表单落在此区域" : "未配置背景图"}
            </Typography.Text>
          </div>
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 4, span: 14 }}>
          <Space>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={saving}
              onClick={save}
            >
              保存配置
            </Button>
            <Button icon={<ReloadOutlined />} onClick={load}>
              重新读取
            </Button>
            <Popconfirm
              title="清除登录背景？"
              description="将关闭自定义背景并删除已上传的图片文件"
              okText="确认"
              cancelText="取消"
              onConfirm={doClear}
            >
              <Button danger icon={<DeleteOutlined />} loading={clearing}>
                清除背景
              </Button>
            </Popconfirm>
          </Space>
        </Form.Item>
      </Form>
    </Card>
  );
}
