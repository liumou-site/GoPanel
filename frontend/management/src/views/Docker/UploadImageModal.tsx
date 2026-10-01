/** Docker 镜像上传弹窗：拖拽归档 → 服务端流式导入（docker load） */
import { useRef, useState } from "react";
import { Modal, Progress, Typography, Upload, message } from "antd";
import { InboxOutlined } from "@ant-design/icons";
import { importDockerImage } from "@/api/docker";
import { reportError } from "@/utils/error";
import "./docker.css";

const { Dragger } = Upload;

/** 允许上传的镜像归档扩展名（与后端校验保持一致） */
const ARCHIVE_ACCEPT = ".tar,.tar.gz,.tgz";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  onCancel: () => void; /** 取消/关闭回调（必填） */
  /** 导入成功后回调（关闭弹窗并刷新列表） */
  onDone: () => void;
}

export default function UploadImageModal({ open, onCancel, onDone }: Props) {
  const [file, setFile] = useState<File | null>(null);
  const [importing, setImporting] = useState(false);
  const [percent, setPercent] = useState(0);
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  /** 打开弹窗时重置上一次的上传状态 */
  const openModal = () => {
    if (open) {
      return;
    }
    setFile(null);
    setPercent(0);
  };

  /** 开始上传并导入：axios 无上传进度回调，用渐变进度提示上传中 */
  const startImport = async () => {
    if (!file) {
      message.warning("请先选择镜像归档文件");
      return;
    }
    setImporting(true);
    setPercent(0);
    timerRef.current = setInterval(() => {
      setPercent((p) => (p < 90 ? p + 2 : p));
    }, 500);
    try {
      const result = await importDockerImage(file);
      setPercent(100);
      const loaded = result?.loaded ?? [];
      const output = (result?.output || "").trim();
      if (loaded.length > 0) {
        message.success(`导入成功：${loaded.join("、")}`);
      } else {
        // 未解析到镜像名时原样回显引擎输出，便于排查
        message.warning(
          output
            ? `已提交导入，引擎输出：${output}`
            : "已提交导入，但引擎未返回结果",
        );
      }
      onDone();
    } catch (err) {
      message.error(reportError(err, "导入镜像失败"));
    } finally {
      if (timerRef.current) {
        clearInterval(timerRef.current);
        timerRef.current = null;
      }
      setImporting(false);
      setPercent(0);
    }
  };

  return (
    <Modal
      title="上传镜像"
      open={open}
      afterOpenChange={openModal}
      onCancel={() => {
        if (!importing) {
          onCancel();
        }
      }}
      onOk={startImport}
      okText="开始导入"
      cancelText="取消"
      okButtonProps={{ disabled: !file, loading: importing }}
      maskClosable={!importing}
    >
      <Dragger
        accept={ARCHIVE_ACCEPT}
        maxCount={1}
        multiple={false}
        disabled={importing}
        beforeUpload={(f) => {
          setFile(f);
          return false; // 阻止 antd 自动上传，由“开始导入”按钮统一提交
        }}
        onRemove={() => setFile(null)}
        fileList={file ? [{ uid: "-1", name: file.name, size: file.size }] : []}
      >
        <p className="ant-upload-drag-icon">
          <InboxOutlined />
        </p>
        <p className="ant-upload-text">点击或拖拽镜像归档到此处</p>
        <p className="ant-upload-hint">
          支持 docker save 导出的 .tar / .tar.gz / .tgz 文件
        </p>
      </Dragger>
      <Typography.Paragraph type="secondary" className="docker-import-tip">
        归档将由服务端流式导入 Docker 引擎（等价于 docker
        load），服务端不留存副本
      </Typography.Paragraph>
      {importing && <Progress percent={percent} status="active" />}
    </Modal>
  );
}
