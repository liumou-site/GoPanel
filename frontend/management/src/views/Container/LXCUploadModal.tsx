/** LXC 本地上传镜像弹窗：rootfs 归档保存为 local/<name>。 */
import { Form, Input, Modal, Upload, message } from "antd";
import { InboxOutlined } from "@ant-design/icons";
import { useEffect, useState } from "react";
import { uploadLXCImage } from "@/api/lxc_image";
import { reportError } from "@/utils/error";

/** 上传 rootfs 归档为 local/<name> 镜像 */
export function LXCUploadModal({
  open,
  onClose,
  onDone,
}: {
  open: boolean;
  onClose: () => void;
  onDone: () => void;
}) {
  const [file, setFile] = useState<File | null>(null);
  const [name, setName] = useState("");
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    if (open) {
      setFile(null);
      setName("");
    }
  }, [open]);

  const submit = async () => {
    if (!file) {
      message.warning("请选择 rootfs 归档");
      return;
    }
    setLoading(true);
    try {
      const item = await uploadLXCImage(file, name);
      message.success(`本地镜像已保存：${item.id}`);
      onDone();
      onClose();
    } catch (err) {
      message.error(reportError(err, "上传 LXC 镜像失败"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      open={open}
      title="上传本地 LXC 镜像"
      onCancel={onClose}
      onOk={() => void submit()}
      confirmLoading={loading}
      okText="上传"
      destroyOnHidden
    >
      <Upload.Dragger
        accept=".tar,.tar.gz,.tgz,.tar.xz,.tar.zst"
        maxCount={1}
        beforeUpload={(next) => {
          setFile(next);
          if (!name)
            setName(next.name.replace(/\.(tar\.(gz|xz|zst)|tgz)$/i, ""));
          return false;
        }}
        onRemove={() => setFile(null)}
        fileList={file ? [{ uid: "local", name: file.name }] : []}
      >
        <p className="ant-upload-drag-icon">
          <InboxOutlined />
        </p>
        <p className="ant-upload-text">点击或拖拽 rootfs 归档到这里</p>
        <p className="ant-upload-hint">
          支持 .tar / .tar.gz / .tgz / .tar.xz / .tar.zst，最大
          2GiB；上传后保存为 local/&lt;名称&gt;。
        </p>
      </Upload.Dragger>
      <Form layout="vertical" style={{ marginTop: 16 }}>
        <Form.Item label="镜像名" required>
          <Input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="例如 alpine-local"
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}
