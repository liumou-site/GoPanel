/** LXC 镜像操作弹窗：从镜像站拉取、上传 rootfs 归档、从镜像创建容器。 */
import { Alert, Form, Input, Modal, Select, Space, message } from "antd";
import { useEffect, useState } from "react";
import { pullLXCImage } from "@/api/lxc_image";
import { reportError } from "@/utils/error";
import type { LXCPullImageOptions } from "@/types/container/lxc_image";

/** 从镜像站拉取镜像到 LXC 缓存（后台任务，过程输出见任务进度弹窗） */
export function LXCPullModal({
  open,
  mirror,
  allowCreate = true,
  initial,
  onClose,
  onTaskCreated,
}: {
  open: boolean;
  mirror: string;
  allowCreate?: boolean;
  /** 从索引选择的行，用于预填发行版/版本/架构/变体 */
  initial?: LXCPullImageOptions | null;
  onClose: () => void;
  /** 拉取任务创建成功后回调（打开任务进度弹窗） */
  onTaskCreated: (taskId: string, title: string) => void;
}) {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    if (open) {
      form.setFieldsValue({
        dist: initial?.dist ?? "alpine",
        release: initial?.release ?? "3.21",
        arch: initial?.arch ?? "amd64",
        variant: initial?.variant ?? "default",
        mirror: initial?.mirror ?? mirror,
      });
    }
  }, [open, mirror, initial, form]);

  const submit = async () => {
    const values = await form.validateFields();
    setLoading(true);
    try {
      const { task_id } = await pullLXCImage(values);
      onTaskCreated(
        task_id,
        `拉取 LXC 镜像：${values.dist} ${values.release} ${values.arch}`,
      );
      onClose();
    } catch (err) {
      message.error(reportError(err, "创建 LXC 镜像拉取任务失败"));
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
