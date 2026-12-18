/** runner-go 自动化部署接入面板：填写管理地址与一次性接入令牌并查看连接状态 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Form,
  Input,
  InputNumber,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from "antd";
import { ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import {
  getRunnerLink,
  resetRunnerLink,
  saveRunnerLink,
} from "@/api/automation";
import type { RunnerLinkData, RunnerLinkStatus } from "@/types/automation";
import { reportError } from "@/utils/error";

function formatTs(ts?: number) {
  if (!ts) return "—";
  return new Date(ts * 1000).toLocaleString();
}

function stateTag(status: RunnerLinkStatus) {
  if (!status.enabled) return <Tag>未启用</Tag>;
  if (status.connected) return <Tag color="green">已连接</Tag>;
  if (status.state === "registering")
    return <Tag color="processing">注册中</Tag>;
  if (status.state === "error") return <Tag color="red">异常</Tag>;
  return <Tag color="orange">已启用未连接</Tag>;
}

export default function RunnerLinkPanel() {
  const [linkForm] = Form.useForm();
  const [linkData, setLinkData] = useState<RunnerLinkData | null>(null);
  const [loadingLink, setLoadingLink] = useState(false);
  const [savingLink, setSavingLink] = useState(false);

  const loadLink = useCallback(async () => {
    setLoadingLink(true);
    try {
      const data = await getRunnerLink();
      setLinkData(data);
      linkForm.setFieldsValue({
        enabled: data.settings.enabled,
        url: data.settings.url,
        name: data.settings.name,
        tags: data.settings.tags,
        capacity: data.settings.capacity,
        insecure_skip_verify: data.settings.insecure_skip_verify,
        enrollment_token: "",
      });
    } catch (err) {
      message.error(reportError(err, "读取 runner-go 接入状态失败"));
    } finally {
      setLoadingLink(false);
    }
  }, [linkForm]);

  useEffect(() => {
    void loadLink();
  }, [loadLink]);

  useEffect(() => {
    const timer = window.setInterval(() => {
      void getRunnerLink()
        .then(setLinkData)
        .catch(() => undefined);
    }, 10000);
    return () => window.clearInterval(timer);
  }, []);

  const saveLink = useCallback(async () => {
    const values = await linkForm.validateFields();
    setSavingLink(true);
    try {
      const data = await saveRunnerLink({
        enabled: !!values.enabled,
        url: values.url || "",
        name: values.name || "",
        tags: values.tags || "",
        capacity: Number(values.capacity || 1),
        enrollment_token: values.enrollment_token || "",
        insecure_skip_verify: !!values.insecure_skip_verify,
      });
      setLinkData(data);
      linkForm.setFieldsValue({ enrollment_token: "" });
      message.success("runner-go 接入设置已保存");
    } catch (err) {
      message.error(reportError(err, "保存 runner-go 接入设置失败"));
    } finally {
      setSavingLink(false);
    }
  }, [linkForm]);

  const resetLink = useCallback(async () => {
    setSavingLink(true);
    try {
      const data = await resetRunnerLink();
      setLinkData(data);
      message.success("已清除节点令牌并重新连接");
    } catch (err) {
      message.error(reportError(err, "重置接入状态失败"));
    } finally {
      setSavingLink(false);
    }
  }, []);

  const status = linkData?.status;
  const tokenSet = linkData?.settings.enrollment_token_set;

  return (
    <Card
      loading={loadingLink}
      title="runner-go 自动化部署接入"
      extra={status ? stateTag(status) : null}
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="在 runner-go「部署节点」生成一次性接入令牌后填写到此处。面板会以部署节点身份上报 deploy,docker,compose,image_deploy 能力（不需要 git、不检出仓库源码）：领取免源码镜像部署任务后拉取镜像，按内联编排重建编排项目，或自动更新引用这些镜像的已安装应用。"
      />
      <Form
        form={linkForm}
        layout="horizontal"
        labelCol={{ span: 5 }}
        wrapperCol={{ span: 17 }}
      >
        <Form.Item label="启用接入" name="enabled" valuePropName="checked">
          <Switch />
        </Form.Item>
        <Form.Item
          label="runner-go 管理地址"
          name="url"
          rules={[{ required: true, message: "请填写 runner-go 管理地址" }]}
          tooltip="例如 https://runner.example.com:12341（无需带 /api/v1）"
        >
          <Input placeholder="https://runner.example.com:12341" allowClear />
        </Form.Item>
        <Form.Item
          label="一次性接入令牌"
          name="enrollment_token"
          tooltip="留空表示沿用已保存的令牌；令牌仅用于首次注册，注册成功后改用节点令牌通信"
          extra={tokenSet ? "已保存接入令牌，留空保持不变" : "尚未设置接入令牌"}
        >
          <Input.Password
            placeholder={
              tokenSet
                ? "••••••（留空不变）"
                : "粘贴 runner-go 部署节点接入令牌"
            }
          />
        </Form.Item>
        <Form.Item
          label="节点名称"
          name="name"
          tooltip="需与 runner-go 接入令牌记录的名称一致（留空默认 gopanel）"
        >
          <Input placeholder="gopanel" allowClear />
        </Form.Item>
        <Form.Item
          label="节点标签"
          name="tags"
          tooltip="逗号分隔，需与接入令牌的标签匹配，默认 deploy"
        >
          <Input placeholder="deploy" allowClear />
        </Form.Item>
        <Form.Item
          label="并发槽位"
          name="capacity"
          tooltip="可同时领取的部署任务数，一般保持 1"
        >
          <InputNumber min={1} max={64} />
        </Form.Item>
        <Form.Item
          label="跳过证书校验"
          name="insecure_skip_verify"
          valuePropName="checked"
        >
          <Switch />
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 5, span: 17 }}>
          <Space>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={savingLink}
              onClick={() => void saveLink()}
            >
              保存并连接
            </Button>
            <Button
              icon={<ReloadOutlined />}
              loading={savingLink}
              onClick={() => void resetLink()}
            >
              重置接入
            </Button>
          </Space>
        </Form.Item>
      </Form>
      {status ? (
        <Descriptions size="small" column={2} bordered style={{ marginTop: 8 }}>
          <Descriptions.Item label="运行状态">
            {status.state || "—"}
          </Descriptions.Item>
          <Descriptions.Item label="节点 ID">
            {status.runner_id || "—"}
          </Descriptions.Item>
          <Descriptions.Item label="最近心跳">
            {formatTs(status.last_heartbeat)}
          </Descriptions.Item>
          <Descriptions.Item label="当前任务">
            {status.current_run || "空闲"}
          </Descriptions.Item>
          <Descriptions.Item label="最近任务">
            {status.last_job_id
              ? `${status.last_job_id} ${status.last_job_result}`
              : "—"}
          </Descriptions.Item>
          <Descriptions.Item label="最近任务时间">
            {formatTs(status.last_job_at)}
          </Descriptions.Item>
          {status.last_error ? (
            <Descriptions.Item label="最近错误" span={2}>
              <Typography.Text type="danger">
                {status.last_error}
              </Typography.Text>
            </Descriptions.Item>
          ) : null}
        </Descriptions>
      ) : null}
    </Card>
  );
}
