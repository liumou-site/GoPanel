/**
 * GitHub 加速站点新增 / 编辑弹窗。
 * 仅自定义站点可编辑；内置与动态节点在表格中只读展示。
 */
import { Form, Input, Modal, Switch, message } from "antd";
import { useCallback, useEffect } from "react";
import { createGithubSite, updateGithubSite } from "@/api/github_accel";
import type {
  GithubAccelSiteView,
  GithubSiteInput,
} from "@/types/manager/settings/github_accel";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean;
  /** 非空表示编辑既有自定义站点 */
  site: GithubAccelSiteView | null;
  onClose: () => void;
  onSaved: () => void;
}

export default function GithubSiteModal({
  open,
  site,
  onClose,
  onSaved,
}: Props) {
  const [form] = Form.useForm();

  useEffect(() => {
    if (!open) {
      return;
    }
    form.setFieldsValue({
      name: site?.name || "",
      prefix: site?.prefix || "",
      enabled: site ? site.enabled : true,
    });
  }, [open, site, form]);

  const submit = useCallback(async () => {
    const values = await form.validateFields();
    const payload: GithubSiteInput = {
      name: (values.name || "").trim(),
      prefix: (values.prefix || "").trim(),
      enabled: Boolean(values.enabled),
    };
    try {
      if (site) {
        await updateGithubSite(site.uuid, payload);
        message.success("站点已更新");
      } else {
        await createGithubSite(payload);
        message.success("站点已创建，正在异步探测");
      }
      onSaved();
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    }
  }, [form, site, onSaved]);

  return (
    <Modal
      open={open}
      title={site ? "编辑加速站点" : "添加加速站点"}
      okText="保存"
      cancelText="取消"
      onOk={() => void submit()}
      onCancel={onClose}
      destroyOnHidden
    >
      <Form form={form} layout="vertical">
        <Form.Item
          label="站点名称"
          name="name"
          rules={[
            { required: true, message: "请输入站点名称" },
            { max: 100, message: "名称最多 100 字符" },
          ]}
        >
          <Input placeholder="例如：自建 ghproxy" allowClear />
        </Form.Item>
        <Form.Item
          label="加速前缀"
          name="prefix"
          extra="https://host[:port]/ 形式；下载时拼接 GitHub 资产路径"
          rules={[
            { required: true, message: "请输入加速前缀" },
            {
              pattern: /^https:\/\/[^/]+\/$/,
              message: "需为 https://host[:port]/ 形式",
            },
          ]}
        >
          <Input placeholder="https://ghproxy.example.com/" allowClear />
        </Form.Item>
        <Form.Item
          label="启用"
          name="enabled"
          valuePropName="checked"
          extra="停用后不参与下载候选与健康巡检"
        >
          <Switch />
        </Form.Item>
      </Form>
    </Modal>
  );
}
