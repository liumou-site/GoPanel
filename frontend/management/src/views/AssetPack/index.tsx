/**
 * 资产包（JSON）导入导出
 *
 * 资产包以 UUID 为天然引用：
 * - 导出：一键打包全部资产（证书 / 代理 / 上游 / 堡垒机 / 数据库等）；
 * - 导入：先校验包内引用完整性，再按 uuid 幂等 upsert；
 *   overwrite 控制 uuid 冲突时是否更新，dry_run 仅校验不落库。
 */
import { useState } from "react";
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Space,
  Table,
  Tag,
  Upload,
  message,
} from "antd";
import { InboxOutlined } from "@ant-design/icons";
import type { UploadFile } from "antd/es/upload/interface";
import PageTitle from "@/components/PageTitle";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";
import {
  exportAssetPackage,
  importAssetPackageFile,
  validateAssetPackageFile,
} from "@/api/assetpack";
import type { AssetReport } from "@/types/assetpack/assetpack";

export default function AssetPack() {
  const [file, setFile] = useState<UploadFile | null>(null);
  const [overwrite, setOverwrite] = useState(true);
  const [dryRun, setDryRun] = useState(false);
  const [busy, setBusy] = useState(false);
  const [report, setReport] = useState<AssetReport | null>(null);

  const doExport = async () => {
    try {
      const blob = await exportAssetPackage();
      const stamp = new Date().toISOString().slice(0, 19).replace(/[-:T]/g, "");
      downloadBlob(blob, `gopanel-assets-${stamp}.json`);
      message.success("资产包已导出");
    } catch (err) {
      message.error(reportError(err, "导出资产包失败"));
    }
  };

  const rawFile = () => file?.originFileObj as File | undefined;

  const run = async (kind: "validate" | "import") => {
    const raw = rawFile();
    if (!raw) {
      message.warning("请先选择资产包文件");
      return;
    }
    setBusy(true);
    try {
      const r =
        kind === "validate"
          ? await validateAssetPackageFile(raw)
          : await importAssetPackageFile(raw, { overwrite, dryRun });
      setReport(r);
      if (kind === "import") {
        message.success(dryRun ? "校验完成（未写入）" : "资产包导入完成");
      } else {
        message.success(r.ok ? "校验通过" : "校验发现缺失引用");
      }
    } catch (err) {
      message.error(reportError(err, "处理资产包失败"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <PageTitle
        title="资产包"
        subTitle="按 UUID 一键打包 / 幂等导入全部资产"
      />
      <Space direction="vertical" size={16} style={{ width: "100%" }}>
        <Card
          title="导出资产包"
          extra={
            <Button type="primary" onClick={doExport}>
              导出并下载
            </Button>
          }
        >
          <Alert
            type="info"
            showIcon
            message="导出全部资产（含 uuid 引用，不含凭据明文之外的敏感信息），用于备份或整体迁移。"
          />
        </Card>

        <Card title="导入资产包">
          <Space direction="vertical" size={16} style={{ width: "100%" }}>
            <Upload.Dragger
              accept=".json"
              maxCount={1}
              multiple={false}
              disabled={busy}
              beforeUpload={(f) => {
                setFile(f as UploadFile);
                setReport(null);
                return false;
              }}
              onRemove={() => {
                setFile(null);
                setReport(null);
              }}
              fileList={file ? [{ uid: "-1", name: file.name }] : []}
            >
              <p className="ant-upload-drag-icon">
                <InboxOutlined />
              </p>
              <p className="ant-upload-text">点击或拖拽资产包 JSON 到此处</p>
            </Upload.Dragger>

            <Space wrap>
              <Checkbox
                checked={overwrite}
                onChange={(e) => setOverwrite(e.target.checked)}
              >
                uuid 冲突时覆盖更新
              </Checkbox>
              <Checkbox
                checked={dryRun}
                onChange={(e) => setDryRun(e.target.checked)}
              >
                仅校验不落库（dry run）
              </Checkbox>
            </Space>

            <Space>
              <Button onClick={() => run("validate")} loading={busy}>
                仅校验
              </Button>
              <Button
                type="primary"
                onClick={() => run("import")}
                loading={busy}
              >
                {dryRun ? "校验" : "校验并导入"}
              </Button>
            </Space>
          </Space>
        </Card>

        {report && (
          <Card title="处理结果">
            <Space direction="vertical" size={16} style={{ width: "100%" }}>
              {report.ok ? (
                <Alert type="success" showIcon message="引用校验通过" />
              ) : (
                <Alert
                  type="error"
                  showIcon
                  message="引用校验未通过，存在缺失引用"
                />
              )}
              <Table
                size="small"
                pagination={false}
                rowKey="key"
                dataSource={report.sections}
                columns={[
                  { title: "分区", dataIndex: "key" },
                  { title: "包内", dataIndex: "total", width: 80 },
                  { title: "新增", dataIndex: "created", width: 80 },
                  { title: "更新", dataIndex: "updated", width: 80 },
                  { title: "跳过", dataIndex: "skipped", width: 80 },
                ]}
              />
              {report.issues.length > 0 && (
                <Table
                  size="small"
                  pagination={false}
                  rowKey={(r) => `${r.section}-${r.field}-${r.uuid}`}
                  dataSource={report.issues}
                  columns={[
                    {
                      title: "分区",
                      dataIndex: "section",
                      render: (v: string) => <Tag>{v}</Tag>,
                    },
                    { title: "引用字段", dataIndex: "field" },
                    { title: "缺失 UUID", dataIndex: "uuid" },
                  ]}
                />
              )}
            </Space>
          </Card>
        )}
      </Space>
    </div>
  );
}
