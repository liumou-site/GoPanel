/** LXC 镜像操作弹窗：从镜像站拉取、上传 rootfs 归档、从镜像创建容器。 */
import {
  Alert,
  Checkbox,
  Form,
  Input,
  Modal,
  Select,
  Space,
  message,
} from "antd";
import { useEffect, useState } from "react";
import { createLXCContainer, pullLXCImage } from "@/api/lxc_image";
import type { LXCImageEntry } from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";

/** 从镜像站拉取镜像到 LXC 缓存 */
export function LXCPullModal({
  open,
  mirror,
  allowCreate = true,
  onClose,
  onDone,
}: {
  open: boolean;
  mirror: string;
  allowCreate?: boolean;
  onClose: () => void;
  onDone: () => void;
}) {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    if (open) {
      form.setFieldsValue({
        dist: "alpine",
        release: "3.21",
        arch: "amd64",
        variant: "default",
        mirror,
      });
    }
  }, [open, mirror, form]);

  const submit = async () => {
    const values = await form.validateFields();
    setLoading(true);
    try {
      const item = await pullLXCImage(values);
      message.success(`镜像已缓存：${item.id}`);
      onDone();
      onClose();
    } catch (err) {
      message.error(reportError(err, "拉取 LXC 镜像失败"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      open={open}
      title="拉取 LXC 镜像"
      onCancel={onClose}
      onOk={() => void submit()}
      confirmLoading={loading}
      okText="开始拉取"
      destroyOnHidden
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        title="镜像下载到 LXC 缓存，不创建容器"
        description={
          allowCreate
            ? "发行版、版本、架构必须存在于镜像站的 index-system 索引中；下载完成后可在列表中直接创建容器。"
            : "发行版、版本、架构必须存在于镜像站的 index-system 索引中；下载完成后可切换为 LXC 引擎再创建容器。"
        }
      />
      <Form form={form} layout="vertical">
        <Space.Compact style={{ width: "100%" }}>
          <Form.Item
            name="dist"
            label="发行版"
            rules={[{ required: true }]}
            style={{ flex: 1 }}
          >
            <Input placeholder="alpine" />
          </Form.Item>
          <Form.Item
            name="release"
            label="版本"
            rules={[{ required: true }]}
            style={{ flex: 1 }}
          >
            <Input placeholder="3.21" />
          </Form.Item>
        </Space.Compact>
        <Space.Compact style={{ width: "100%" }}>
          <Form.Item
            name="arch"
            label="架构"
            rules={[{ required: true }]}
            style={{ flex: 1 }}
          >
            <Select
              options={["amd64", "arm64", "armhf", "i386", "riscv64"].map(
                (value) => ({
                  value,
                  label: value,
                }),
              )}
            />
          </Form.Item>
          <Form.Item name="variant" label="变体" style={{ flex: 1 }}>
            <Input placeholder="default" />
          </Form.Item>
        </Space.Compact>
        <Form.Item name="mirror" label="镜像站" rules={[{ required: true }]}>
          <Input placeholder="https://mirrors.sdu.edu.cn/lxc-images" />
        </Form.Item>
      </Form>
    </Modal>
  );
}

/** 从已有缓存 / 本地镜像创建 LXC 容器 */
export function LXCCreateModal({
  image,
  onClose,
  onDone,
}: {
  image: LXCImageEntry | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [startError, setStartError] = useState("");
  useEffect(() => {
    if (image) {
      const base =
        image.source === "local"
          ? image.release
          : `${image.dist}-${image.release}-${image.arch}`;
      const suggested = base
        .toLowerCase()
        .replace(/[^a-z0-9._-]+/g, "-")
        .replace(/^-+|-+$/g, "");
      form.setFieldsValue({ name: suggested, start: true });
      setStartError("");
    }
  }, [image, form]);

  const submit = async () => {
    if (!image) return;
    const values = await form.validateFields();
    setLoading(true);
    try {
      const res = await createLXCContainer({
        ...values,
        image_id: image.id,
        mirror: image.server,
      });
      if (res.start_error) {
        setStartError(res.start_error);
        message.warning("容器已创建，但启动失败");
        onDone();
      } else {
        message.success(
          `容器 ${res.name} 已创建${res.started ? "并启动" : ""}`,
        );
        onDone();
        onClose();
      }
    } catch (err) {
      message.error(reportError(err, "创建 LXC 容器失败"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      open={!!image}
      title={`从镜像创建容器${image ? ` · ${image.name}` : ""}`}
      onCancel={onClose}
      onOk={() => void submit()}
      confirmLoading={loading}
      okText="创建"
      destroyOnHidden
    >
      {startError ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          title="容器已创建，但启动失败"
          description={startError}
        />
      ) : null}
      <Form form={form} layout="vertical">
        <Form.Item
          name="name"
          label="容器名"
          rules={[
            { required: true },
            {
              pattern: /^[A-Za-z0-9._-]+$/,
              message: "仅字母数字、点、下划线、连字符",
            },
          ]}
        >
          <Input placeholder="例如 alpine-3-21" />
        </Form.Item>
        <Form.Item name="start" valuePropName="checked">
          <Checkbox>创建完成后立即启动</Checkbox>
        </Form.Item>
      </Form>
    </Modal>
  );
}
