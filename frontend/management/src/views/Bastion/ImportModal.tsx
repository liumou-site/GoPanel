/**
 * 主机清单导入弹窗
 *
 * 支持上传本地 SSH 配置（~/.ssh/config）或自建清单（txt/csv）批量导入主机：
 * - 自动识别格式，也可手动指定 ssh_config / 逐行清单
 * - 清单通常不含凭据，可在此统一指定登录用户与密码/私钥
 * - 同名主机默认跳过，可选择覆盖更新（地址或用户有差异时才更新）
 * 导入完成后展示逐条处理结果。
 */
import { useEffect, useState } from "react";
import { Alert, Form, Modal, Upload, message } from "antd";
import { InboxOutlined } from "@ant-design/icons";
import type { UploadFile } from "antd/es/upload/interface";
import { importBastionHosts } from "@/api/bastionTransfer";
import type { BastionImportResult } from "@/types/bastion/response";
import type { BastionGroup } from "@/types/bastion/response";
import { reportError } from "@/utils/error";
import ImportOptionsForm, { EMPTY_FORM } from "./ImportOptionsForm";
import ImportResult from "./ImportResult";
import "./bastion.css";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  groups: BastionGroup[]; /** 可选分组列表（必填） */
  onCancel: () => void; /** 取消/关闭回调（必填） */
  onDone: () => void; /** 导入完成回调（必填） */
}

const ACCEPT = ".conf,.config,.cfg,.txt,.csv,.list,.hosts";

export default function ImportModal({ open, groups, onCancel, onDone }: Props) {
  const [form] = Form.useForm<typeof EMPTY_FORM>();
  const [file, setFile] = useState<UploadFile | null>(null);
  const [importing, setImporting] = useState(false);
  const [result, setResult] = useState<BastionImportResult | null>(null);
  const authType = Form.useWatch("auth_type", form);
  const groupMode = Form.useWatch("group_mode", form);

  useEffect(() => {
    if (open) {
      form.setFieldsValue(EMPTY_FORM);
      setFile(null);
      setResult(null);
    }
  }, [open, form]);

  const startImport = async () => {
    const raw = file?.originFileObj;
    if (!raw) {
      message.warning("请先选择要导入的清单文件");
      return;
    }
    const values = form.getFieldsValue();
    setImporting(true);
    try {
      const res = await importBastionHosts(raw, {
        format: values.format,
        group_mode: values.group_mode,
        group_uuid: values.group_uuid,
        username: values.username,
        auth_type: values.auth_type || "",
        password: values.auth_type === "password" ? values.password : "",
        private_key: values.auth_type === "key" ? values.private_key : "",
        passphrase: values.auth_type === "key" ? values.passphrase : "",
        remark: values.remark,
        overwrite: values.overwrite,
      });
      setResult(res);
      message.success(
        `导入完成：新增 ${res.created} 台，更新 ${res.updated} 台，跳过 ${res.skipped} 台`,
      );
      onDone();
    } catch (err) {
      message.error(reportError(err, "导入失败"));
    } finally {
      setImporting(false);
    }
  };

  const close = () => {
    if (importing) {
      return;
    }
    onCancel();
  };

  return (
    <Modal
      title="导入主机清单"
      open={open}
      onCancel={close}
      onOk={startImport}
      okText="开始导入"
      cancelText={result ? "关闭" : "取消"}
      confirmLoading={importing}
      mask={{ closable: !importing }}
      width={720}
      destroyOnHidden
    >
      <Alert
        className="bastion-form-alert"
        type="info"
        showIcon
        title="支持上传本地 ~/.ssh/config 或自建清单（每行：地址[:端口] 用户 名称 分组）"
      />
      <Upload.Dragger
        accept={ACCEPT}
        maxCount={1}
        multiple={false}
        disabled={importing}
        beforeUpload={(f) => {
          setFile(f as UploadFile);
          return false; // 阻止自动上传，由「开始导入」统一提交
        }}
        onRemove={() => setFile(null)}
        fileList={file ? [{ uid: "-1", name: file.name }] : []}
      >
        <p className="ant-upload-drag-icon">
          <InboxOutlined />
        </p>
        <p className="ant-upload-text">点击或拖拽清单文件到此处</p>
        <p className="ant-upload-hint">
          支持 ssh_config、.txt、.csv 等纯文本清单
        </p>
      </Upload.Dragger>
      <ImportOptionsForm
        form={form}
        groups={groups}
        authType={authType}
        groupMode={groupMode}
      />
      {result && <ImportResult result={result} />}
    </Modal>
  );
}
