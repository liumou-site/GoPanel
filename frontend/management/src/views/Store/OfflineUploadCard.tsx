/**
 * 离线安装上传卡：选择「专用配置文件（app.toml）+ 主应用包」两份文件，点
 * 「校验并登记」统一提交；后端校验通过即完成应用登记，结果卡展示登记信息、
 * 归档内镜像与注意事项，可直接进入既有安装向导。
 *
 * 上传即校验：配置文件可解析、字段齐全、架构匹配、归档与类型一致，全部通过才会
 * 登记应用；校验不过时后端返回 400 与具体原因，不会留下半截记录（错误提示由
 * 调用方统一处理）。
 */
import { useState } from "react";
import {
  Alert,
  Button,
  Card,
  Col,
  Row,
  Space,
  Typography,
  Upload,
  message,
} from "antd";
import { CloudUploadOutlined, InboxOutlined } from "@ant-design/icons";
import { uploadStoreOfflinePackage } from "@/api/store";
import type { StoreOfflineUploadResult } from "@/types/store/response";
import { reportError } from "@/utils/error";

/** 部署类型标签（与向导 / 市场筛选口径一致） */
export const OFFLINE_TYPE_LABELS: Record<string, string> = {
  docker: "Docker 容器",
  binary: "二进制 + systemd",
};

interface OfflineUploadCardProps {
  /** 上传校验通过（登记完成）后回调：父级刷新列表并展示结果卡 */
  onRegistered: (result: StoreOfflineUploadResult) => void;
}

export default function OfflineUploadCard({
  onRegistered,
}: OfflineUploadCardProps) {
  const [configFile, setConfigFile] = useState<File | null>(null);
  const [archiveFile, setArchiveFile] = useState<File | null>(null);
  const [uploading, setUploading] = useState(false);

  const resetPicked = () => {
    setConfigFile(null);
    setArchiveFile(null);
  };

  const doUpload = async () => {
    if (!configFile || !archiveFile) {
      message.warning("请先选择专用配置文件（app.toml）与主应用包");
      return;
    }
    setUploading(true);
    try {
      const res = await uploadStoreOfflinePackage(configFile, archiveFile);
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

  /** 上传区：config 与 archive 两个选择框（不自动上传，点「校验并登记」统一提交） */
  return (
    <Card
      title={
        <Space size={8}>
          <CloudUploadOutlined />
          上传离线安装包
        </Space>
      }
    >
      <Space direction="vertical" size={16} style={{ width: "100%" }}>
        <Alert
          type="info"
          showIcon
          message="离线安装包由「主应用包 + 专用配置文件」两个文件组成"
          description={
            <Typography.Paragraph style={{ marginBottom: 0 }}>
              主应用包：docker 应用为{" "}
              <Typography.Text code>docker save</Typography.Text>{" "}
              导出的镜像归档（.tar / .tar.gz）；二进制应用为可分发压缩包
              （.tar.gz / .tgz）。专用配置文件为与商店应用描述同规范的
              <Typography.Text code>app.toml</Typography.Text>
              （顶层声明 ident、name、version、type 与应用内容，docker 提供
              compose 模板，binary 提供 [binary]
              段）。上传后先做数据有效性校验，
              通过后进入既有安装向导；安装时镜像从本地归档加载（binary 直接解压
              压缩包），全程无需访问外网。
            </Typography.Paragraph>
          }
        />
        <Row gutter={16}>
          <Col span={12}>
            <Upload.Dragger
              accept=".toml"
              maxCount={1}
              multiple={false}
              disabled={uploading}
              beforeUpload={(f) => {
                setConfigFile(f as File);
                return false;
              }}
              onRemove={() => setConfigFile(null)}
              fileList={
                configFile ? [{ uid: "-1", name: configFile.name }] : []
              }
            >
              <p className="ant-upload-drag-icon">
                <InboxOutlined />
              </p>
              <p className="ant-upload-text">专用配置文件 app.toml</p>
              <p className="ant-upload-hint">与商店应用描述同规范（≤ 1 MiB）</p>
            </Upload.Dragger>
          </Col>
          <Col span={12}>
            <Upload.Dragger
              accept=".tar,.tar.gz,.tgz,.gz"
              maxCount={1}
              multiple={false}
              disabled={uploading}
              beforeUpload={(f) => {
                setArchiveFile(f as File);
                return false;
              }}
              onRemove={() => setArchiveFile(null)}
              fileList={
                archiveFile ? [{ uid: "-1", name: archiveFile.name }] : []
              }
            >
              <p className="ant-upload-drag-icon">
                <InboxOutlined />
              </p>
              <p className="ant-upload-text">主应用包</p>
              <p className="ant-upload-hint">
                docker 镜像归档 tar / 二进制 .tar.gz（≤ 2 GiB）
              </p>
            </Upload.Dragger>
          </Col>
        </Row>
        <Space>
          <Button
            type="primary"
            loading={uploading}
            disabled={!configFile || !archiveFile}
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
