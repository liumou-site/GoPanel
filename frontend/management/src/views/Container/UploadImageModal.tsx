/** Docker 镜像上传弹窗：拖拽归档 → 创建后台导入任务 → 实时日志
 *
 * 归档上限 2GiB、引擎侧解包常见数分钟，同步导入必然撞前端 15 秒超时
 * （而且最糟的形态是「前端报超时、引擎还在 load」，用户会重复上传）。
 * 现在上传只负责把包传到服务端落临时文件，加载进度走任务日志文件实时渲染。
 */
import { useState } from "react";
import { Modal, Typography, Upload, message } from "antd";
import { InboxOutlined } from "@ant-design/icons";
import { importDockerImage } from "@/api/container";
import { reportError, taskFailureMessage } from "@/utils/error";
import TaskProgress from "@/components/TaskProgress";
import EngineTargetSelect from "./EngineTargetSelect";
import "./container.css";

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
  const [uploading, setUploading] = useState(false);
  const [taskId, setTaskId] = useState("");
  const [endpoint, setEndpoint] = useState<string | undefined>();

  /** 关闭弹窗时清空上一次的上传状态 */
  const resetAndClose = () => {
    setFile(null);
    setTaskId("");
    setEndpoint(undefined);
    onCancel();
  };

  /** 上传归档并创建后台导入任务（上传完成即返回 task_id） */
  const startImport = async () => {
    if (!file) {
      message.warning("请先选择镜像归档文件");
      return;
    }
    setUploading(true);
    try {
      const result = await importDockerImage(file, endpoint);
      setFile(null);
      setTaskId(result.task_id);
    } catch (err) {
      message.error(reportError(err, "导入镜像失败"));
    } finally {
      setUploading(false);
    }
  };

  // 任务创建后切换到实时进度视图（与任务中心共用 TaskProgress）
  if (taskId) {
    return (
      <Modal
        title="导入镜像"
        open={open}
        footer={null}
        width={640}
        destroyOnHidden
        onCancel={resetAndClose}
      >
        <TaskProgress
          taskId={taskId}
          subject="导入镜像"
          runningHint="正在后台加载归档，可关闭本窗口稍后在「任务中心」查看"
          onSuccess={onDone}
          onFail={(t) => message.error(taskFailureMessage(t))}
        />
      </Modal>
    );
  }

  return (
    <Modal
      title="上传镜像"
      open={open}
      onCancel={() => {
        if (!uploading) {
          resetAndClose();
        }
      }}
      onOk={startImport}
      okText="开始导入"
      cancelText="取消"
      okButtonProps={{ disabled: !file, loading: uploading }}
      mask={{ closable: !uploading }}
    >
      <div className="docker-import-target">
        <Typography.Text strong>目标引擎</Typography.Text>
        <EngineTargetSelect
          open={open}
          value={endpoint}
          onChange={setEndpoint}
          disabled={uploading}
          placeholder="当前默认引擎"
        />
        <Typography.Text type="secondary">
          留空使用当前默认引擎；普通用户 Podman/Kiri
          请选择对应用户引擎，镜像会导入到该引擎。
        </Typography.Text>
      </div>
      <Dragger
        accept={ARCHIVE_ACCEPT}
        maxCount={1}
        multiple={false}
        disabled={uploading}
        beforeUpload={(f) => {
          setFile(f);
          return false; // 阻止 antd 自动上传，由「开始导入」按钮统一提交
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
        上传完成后由后台任务流式载入所选引擎（等价于 docker
        load），加载进度可在弹窗内实时查看
      </Typography.Paragraph>
    </Modal>
  );
}
