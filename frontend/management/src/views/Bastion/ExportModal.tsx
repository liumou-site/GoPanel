/**
 * 主机清单导出弹窗
 *
 * 导出当前筛选条件下的受管主机，用于备份、迁移或直接交给 ssh 命令使用：
 * - 支持 ssh_config（~/.ssh/config）与逐行清单（txt）两种格式
 * - 默认不含任何凭据；勾选导出凭据时需通过安全码校验（若已开启防护）
 * - 勾选私钥时打包为 zip（含清单 + keys/ 私钥文件），避免私钥塞进配置文件
 */
import { useEffect, useState } from "react";
import {
  Alert,
  Checkbox,
  Descriptions,
  Form,
  Input,
  Modal,
  Radio,
  message,
} from "antd";
import { DownloadOutlined } from "@ant-design/icons";
import { exportBastionHosts } from "@/api/bastionTransfer";
import type {
  BastionExportFormat,
  BastionExportResult,
} from "@/types/bastion/response";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";
import "./bastion.css";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  /** 当前列表筛选条件，导出时沿用 */
  filters: { keyword?: string; group_uuid?: string };
  onCancel: () => void; /** 取消/关闭回调（必填） */
}

const EMPTY_FORM = {
  format: "ssh_config" as BastionExportFormat,
  include_credentials: false,
  include_password: false,
  include_private_key: false,
  include_passphrase: false,
  security_code: "",
};

/** base64 文本解码为二进制 Blob（用于 zip 下载） */
function base64ToBlob(payload: string, type: string): Blob {
  const binary = window.atob(payload);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  return new Blob([bytes], { type });
}

export default function ExportModal({ open, filters, onCancel }: Props) {
  const [form] = Form.useForm<typeof EMPTY_FORM>();
  const [exporting, setExporting] = useState(false);
  const [result, setResult] = useState<BastionExportResult | null>(null);
  const includeCredentials = Form.useWatch("include_credentials", form);
  const includePrivateKey = Form.useWatch("include_private_key", form);

  useEffect(() => {
    if (open) {
      form.setFieldsValue(EMPTY_FORM);
      setResult(null);
    }
  }, [open, form]);

  const startExport = async () => {
    const values = form.getFieldsValue();
    // 安全码是否必填由后端依据防护开关判定，前端不臆测，留空即交由后端校验
    setExporting(true);
    try {
      const res = await exportBastionHosts({
        format: values.format,
        keyword: filters.keyword,
        group_uuid: filters.group_uuid,
        include_password: values.include_credentials && values.include_password,
        include_private_key:
          values.include_credentials && values.include_private_key,
        include_passphrase:
          values.include_credentials && values.include_passphrase,
        security_code: values.include_credentials ? values.security_code : "",
      });
      const isZip = res.encoding === "base64";
      const blob = isZip
        ? base64ToBlob(res.content, "application/zip")
        : new Blob([res.content], { type: "text/plain;charset=utf-8" });
      downloadBlob(blob, res.name);
      setResult(res);
      message.success(`已导出 ${res.total} 台主机`);
      if (values.include_credentials) {
        message.warning("导出文件含凭据明文，请妥善保管并及时删除", 6);
      }
    } catch (err) {
      message.error(reportError(err, "导出失败"));
    } finally {
      setExporting(false);
    }
  };

  const close = () => {
    if (exporting) {
      return;
    }
    onCancel();
  };

  return (
    <Modal
      title="导出主机清单"
      open={open}
      onCancel={close}
      onOk={startExport}
      okText="导出并下载"
      cancelText={result ? "关闭" : "取消"}
      confirmLoading={exporting}
      mask={{ closable: !exporting }}
      width={640}
      destroyOnHidden
    >
      <Alert
        className="bastion-form-alert"
        type="info"
        showIcon
        title={
          filters.keyword || filters.group_uuid
            ? "将导出当前筛选范围内的主机（与列表中可见的筛选条件一致）"
            : "将导出全部受管主机"
        }
      />

      <Form form={form} layout="vertical">
        <Form.Item
          label="导出格式"
          name="format"
          tooltip="ssh_config 可直接给 ssh 命令使用；逐行清单便于再次导入本面板"
        >
          <Radio.Group>
            <Radio.Button value="ssh_config">
              SSH 配置（ssh_config）
            </Radio.Button>
            <Radio.Button value="inventory">主机清单（txt）</Radio.Button>
          </Radio.Group>
        </Form.Item>

        <Form.Item name="include_credentials" valuePropName="checked">
          <Checkbox>包含凭据（密码 / 私钥，导出为明文）</Checkbox>
        </Form.Item>

        {includeCredentials && (
          <>
            <Alert
              type="warning"
              showIcon
              className="bastion-form-alert"
              title="凭据将以明文写入导出文件，请仅在可信环境保存；开启安全码防护时需先通过校验"
            />
            <Form.Item name="include_password" valuePropName="checked">
              <Checkbox>
                导出密码（写入 ssh_config 注释，供 sshpass 等工具使用）
              </Checkbox>
            </Form.Item>
            <Form.Item name="include_private_key" valuePropName="checked">
              <Checkbox>
                导出私钥（打包为 zip，含 keys/ 目录与清单文件）
              </Checkbox>
            </Form.Item>
            <Form.Item name="include_passphrase" valuePropName="checked">
              <Checkbox>导出私钥口令</Checkbox>
            </Form.Item>
            <Form.Item
              label="安全码"
              name="security_code"
              tooltip="未开启安全码防护时可留空"
            >
              <Input.Password placeholder="可选，已开启防护时必填" />
            </Form.Item>
          </>
        )}
      </Form>

      {result && (
        <Descriptions
          className="bastion-export-summary"
          size="small"
          column={1}
          items={[
            { key: "total", label: "导出主机", children: `${result.total} 台` },
            {
              key: "file",
              label: "文件名",
              children: `${result.name}${includePrivateKey ? "（zip 包）" : ""}`,
            },
          ]}
        />
      )}

      {result?.warnings.map((w) => (
        <Alert key={w} type="warning" showIcon title={w} />
      ))}

      <p className="bastion-export-tip">
        <DownloadOutlined /> 文件已开始下载，可再次调整选项重新导出。
      </p>
    </Modal>
  );
}
