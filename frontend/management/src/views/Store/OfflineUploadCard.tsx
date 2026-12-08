/**
 * 离线安装上传卡：选择**单文件**离线安装组合包（应用商店导出的
 * gopanel-*-offline.tar.gz，内含专用配置 app.toml 与主应用包），点
 * 「校验并登记」统一提交；后端校验通过即完成应用登记，结果卡展示登记信息、
 * 归档内镜像与注意事项，可直接进入既有安装向导。
 *
 * 上传即校验：配置可解析、字段齐全、架构匹配、归档与类型一致，全部通过才会
 * 登记应用；标识与既有应用 / 安装记录冲突时以警告放行（覆盖安装）。
 * 校验不过时后端返回 400 与具体原因，不会留下半截记录（错误提示由
 * 调用方统一处理）。
 */
import { useState } from "react";
import { Alert, Button, Card, Space, Typography, Upload, message } from "antd";
import { CloudUploadOutlined, InboxOutlined } from "@ant-design/icons";
import { uploadStoreOfflinePackage } from "@/api/store";
import type { StoreOfflineUploadResult } from "@/types/store/response";
import { reportError } from "@/utils/error";

/** 部署类型标签（与向导 / 市场筛选口径一致） */
export const OFFLINE_TYPE_LABELS: Record<string, string> = {
  docker: "Docker 容器",
  binary: "二进制 + systemd",
  package: "原生安装包",
};

interface OfflineUploadCardProps {
  /** 上传校验通过（登记完成）后回调：父级刷新列表并展示结果卡 */
  onRegistered: (result: StoreOfflineUploadResult) => void;
}

export default function OfflineUploadCard({
  onRegistered,
}: OfflineUploadCardProps) {
  const [packageFile, setPackageFile] = useState<File | null>(null);
  const [uploading, setUploading] = useState(false);

  const resetPicked = () => {
    setPackageFile(null);
  };

  const doUpload = async () => {
    if (!packageFile) {
      message.warning("请先选择离线安装组合包");
      return;
    }
    setUploading(true);
    try {
      const res = await uploadStoreOfflinePackage(packageFile);
      message.success(`离线安装包校验通过：${res.name} v${res.version}`);
      resetPicked();
      onRegistered(res);
    } catch (err) {
      // 校验失败后端返回 400 与具体原因，不会登记任何应用记录
      message.error(reportError(err, "上传离线安装包失败"));
    } finally {
      setUploading(false);
    }
  };

  /** 上传区：单个组合包选择框（不自动上传，点「校验并登记」统一提交） */
  return (
    <Card
      title={
        <Space size={8}>
          <CloudUploadOutlined />
          上传离线安装包
        </Space>
      }
    >
      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        <Alert
          type="info"
          showIcon
          title="上传应用商店导出的单文件离线安装组合包"
          description={
            <Typography.Paragraph style={{ marginBottom: 0 }}>
              组合包为 gzip 压缩包（gopanel-*-offline.tar.gz，≤ 2
              GiB），内含专用配置 app.toml 与主应用包（docker 镜像归档 /
              二进制压缩包）。上传后先做数据有效性校验，通过后进入既有安装向导；
              安装时镜像从本地归档加载（binary
              直接解压压缩包），全程无需访问外网。
              应用标识与既有应用或已安装版本相同时会以警告放行——安装即覆盖现有安装。
            </Typography.Paragraph>
          }
        />
        <Upload.Dragger
          accept=".tar.gz,.tgz,.gz"
          maxCount={1}
          multiple={false}
          disabled={uploading}
          beforeUpload={(f) => {
            setPackageFile(f as File);
            return false;
          }}
          onRemove={() => setPackageFile(null)}
          fileList={packageFile ? [{ uid: "-1", name: packageFile.name }] : []}
        >
          <p className="ant-upload-drag-icon">
            <InboxOutlined />
          </p>
          <p className="ant-upload-text">离线安装组合包</p>
          <p className="ant-upload-hint">
            应用商店导出的 gopanel-*-offline.tar.gz（≤ 2 GiB）
          </p>
        </Upload.Dragger>
        <Space>
          <Button
            type="primary"
            loading={uploading}
            disabled={!packageFile}
            onClick={doUpload}
          >
            校验并登记
          </Button>
          <Button disabled={uploading} onClick={resetPicked}>
            清空重选
          </Button>
        </Space>
      </Space>
    </Card>
  );
}
