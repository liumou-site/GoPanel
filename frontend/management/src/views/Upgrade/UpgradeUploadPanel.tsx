/** 手动上传升级包面板（升级区域右半，可选填 SHA256SUMS 摘要，填了就做一重校验） */

import { Button, Form, Input, Progress } from "antd";
import { CloudUploadOutlined } from "@ant-design/icons";
import UpgradeFilePicker from "./UpgradeFilePicker";
import "./upgrade.css";

/** 升级包扩展名（与后端 spoolUpload 口径一致：只认 .tar.gz 压缩包） */
const PACKAGE_ACCEPT = ".tar.gz,.tgz,application/gzip,application/x-gzip";

interface UpgradeUploadPanelProps {
  file: File | null; /** 已选中的升级包（null 表示尚未选择，必填） */
  loading: boolean; /** 上传中状态（必填） */
  progress: number; /** 上传进度百分比（必填） */
  checksum: string; /** 用户填写的 SHA256SUMS 文本（必填） */
  onFileChange: (file: File | null) => void; /** 文件选择变更回调（必填） */
  onChecksumChange: (value: string) => void; /** 摘要输入变更回调（必填） */
  onUpload: () => void; /** 点击开始上传按钮回调（必填） */
}

export default function UpgradeUploadPanel({
  file,
  loading,
  progress,
  checksum,
  onFileChange,
  onChecksumChange,
  onUpload,
}: UpgradeUploadPanelProps) {
  return (
    <section className="upgrade-pane">
      <div className="upgrade-pane-head">
        <span className="upgrade-pane-title">手动上传升级包</span>
      </div>
      <Form
        layout="horizontal"
        labelCol={{ flex: "96px" }}
        wrapperCol={{ flex: "auto" }}
      >
        <Form.Item label="升级文件">
          <UpgradeFilePicker
            file={file}
            accept={PACKAGE_ACCEPT}
            title="点击或拖拽升级包到此处"
            hint="支持 .tar.gz / .tgz 压缩包，包内为同名裸二进制"
            disabled={loading}
            onFileChange={onFileChange}
          />
          <p className="upgrade-hint">
            上传内容与在线下载的发布附件一致（.tar.gz
            压缩包，包内为同名裸二进制），后端会校验包内二进制格式；
            校验通过后需重启面板生效
          </p>
        </Form.Item>
        <Form.Item label="SHA256SUMS">
          <Input.TextArea
            rows={3}
            value={checksum}
            placeholder={`把发布页的 SHA256SUMS 内容（或「摘要 + 文件名」一行）粘到这里，例如：
a1b2…   GoPanel-linux-amd64.tar.gz`}
            onChange={(e) => onChecksumChange(e.target.value)}
          />
          <p className="upgrade-hint">
            填写后会与压缩包本体比对，不一致直接拒绝；不填写则只校验包内二进制格式，
            建议从发布页复制以避免离线升级绕过校验
          </p>
        </Form.Item>
        {(loading || progress > 0) && (
          <Form.Item label="上传进度">
            <Progress
              percent={progress}
              status={loading ? "active" : "normal"}
            />
          </Form.Item>
        )}
        <Form.Item label=" " colon={false}>
          <Button
            type="primary"
            icon={<CloudUploadOutlined />}
            loading={loading}
            disabled={!file}
            onClick={onUpload}
          >
            开始上传
          </Button>
        </Form.Item>
      </Form>
    </section>
  );
}
