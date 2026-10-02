/** 本模块共用的文件拖拽选择区：虚线玻璃框 + 主题色徽标 + 已选文件胶囊。
    深浅主题由 upgrade.css 的主题令牌统一适配，样式类名统一 upgrade- 前缀 */

import { Button, Upload } from "antd";
import {
  CloseOutlined,
  FileZipOutlined,
  InboxOutlined,
} from "@ant-design/icons";
import { formatBytes } from "@/utils/format";

interface UpgradeFilePickerProps {
  file: File | null; /** 已选中文件（null 表示尚未选择，必填） */
  accept: string; /** 可选文件类型（同 input accept 写法，必填） */
  title: string; /** 拖拽区主文案（必填） */
  hint: string; /** 拖拽区副文案（必填） */
  disabled: boolean; /** 是否禁用（上传中，必填） */
  onFileChange: (file: File | null) => void; /** 文件选择 / 移除回调（必填） */
}

export default function UpgradeFilePicker({
  file,
  accept,
  title,
  hint,
  disabled,
  onFileChange,
}: UpgradeFilePickerProps) {
  return (
    <>
      <Upload.Dragger
        className="upgrade-upload"
        accept={accept}
        multiple={false}
        maxCount={1}
        disabled={disabled}
        showUploadList={false}
        beforeUpload={(picked) => {
          // 只记下文件并阻止 antd 自动上传，实际提交由调用方的按钮触发
          onFileChange(picked);
          return false;
        }}
      >
        <span className="upgrade-upload-icon">
          <InboxOutlined />
        </span>
        <p className="upgrade-upload-title">{title}</p>
        <p className="upgrade-upload-hint">{hint}</p>
      </Upload.Dragger>
      {file ? (
        <div className="upgrade-file-chip">
          <FileZipOutlined className="upgrade-file-icon" />
          <span className="upgrade-file-name" title={file.name}>
            {file.name}
          </span>
          <span className="upgrade-file-size">{formatBytes(file.size)}</span>
          <Button
            type="text"
            size="small"
            disabled={disabled}
            aria-label="移除已选文件"
            icon={<CloseOutlined />}
            onClick={() => onFileChange(null)}
          />
        </div>
      ) : null}
    </>
  );
}
