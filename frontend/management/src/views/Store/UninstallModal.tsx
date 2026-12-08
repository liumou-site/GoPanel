/** 卸载确认对话框：预览动作 + 级联勾选关联资源（网站 → 上游 → 后端节点；无网站绑定时从上游起勾）+ 独立勾选同步删除关联数据库 */
import { useEffect, useState } from "react";
import { Checkbox, Modal, Spin, Typography, message } from "antd";
import { uninstallStoreApp } from "@/api/storeInstalled";
import type { StoreInstalledItem } from "@/types/store/response";
import { reportError } from "@/utils/error";

interface UninstallModalProps {
  open: boolean;
  record: StoreInstalledItem | null;
  onClose: () => void;
  /** 卸载成功后回调（刷新列表与统计） */
  onSuccess: () => void;
}

/** 关联资源名清单（预览接口返回；空清单表示无关联，对应勾选框禁用） */
interface RelatedNames {
  sites: string[];
  upstreams: string[];
  nodes: string[];
  /** 安装时创建的关联数据库（实例 / 库名展示串） */
  databases: string[];
}

const EMPTY_RELATED: RelatedNames = {
  sites: [],
  upstreams: [],
  nodes: [],
  databases: [],
};

export default function UninstallModal({
  open,
  record,
  onClose,
  onSuccess,
}: UninstallModalProps) {
  const [loading, setLoading] = useState(false);
  const [preview, setPreview] = useState("");
  const [related, setRelated] = useState<RelatedNames>(EMPTY_RELATED);
  const [deleteVolumes, setDeleteVolumes] = useState(false);
  const [deleteImages, setDeleteImages] = useState(false);
  const [removeDir, setRemoveDir] = useState(false);
  const [cleanupSites, setCleanupSites] = useState(false);
  const [cleanupUpstreams, setCleanupUpstreams] = useState(false);
  const [cleanupNodes, setCleanupNodes] = useState(false);
  const [cleanupDatabases, setCleanupDatabases] = useState(false);

  // 打开时拉取动作预览与关联资源清单（execute=0 无副作用），并重置勾选
  useEffect(() => {
    if (!open || !record) {
      return;
    }
    setPreview("");
    setRelated(EMPTY_RELATED);
    setDeleteVolumes(false);
    setDeleteImages(false);
    setRemoveDir(false);
    setCleanupSites(false);
    setCleanupUpstreams(false);
    setCleanupNodes(false);
    setCleanupDatabases(false);
    setLoading(true);
    uninstallStoreApp(record.id, false)
      .then((res) => {
        setPreview(res.logs);
        setRelated({
          sites: res.sites || [],
          upstreams: res.upstreams || [],
          nodes: res.nodes || [],
          databases: (res.databases || []).map(
            (m) => `${m.instance_name} / ${m.name}`,
          ),
        });
      })
      .catch((err) => message.error(reportError(err, "读取卸载预览失败")))
      .finally(() => setLoading(false));
  }, [open, record]);

  const handleOk = async () => {
    if (!record) {
      return;
    }
    setLoading(true);
    try {
      await uninstallStoreApp(record.id, true, {
        deleteVolumes,
        deleteImages,
        removeDir,
        cleanupSites,
        cleanupUpstreams,
        cleanupNodes,
        cleanupDatabases,
      });
      message.success("卸载完成");
      onClose();
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "卸载失败"));
    } finally {
      setLoading(false);
    }
  };

  // 级联可用性：有网站绑定时勾了网站才能勾上游；网站无绑定时起点下沉到
  // 上游（上游可独立勾选），勾了上游才能勾后端节点（与清理顺序一致）
  const hasSites = related.sites.length > 0;
  const hasUpstreams = related.upstreams.length > 0;
  const hasNodes = related.nodes.length > 0;
  const sitesReady = cleanupSites && hasSites;
  const upstreamsReady = hasUpstreams && (sitesReady || !hasSites);
  // 二进制与原生包应用由 systemd 管理，卸载不经过 docker（卷 / 镜像勾选不适用）
  const isBinary = record?.type === "binary";
  const isPackage = record?.type === "package";
  const nonContainer = isBinary || isPackage;

  /** 关联资源名清单（勾选后展开，次要文字随主题切换） */
  const renderNames = (names: string[]) =>
    names.length > 0 ? (
      <Typography.Text
        type="secondary"
        style={{ fontSize: 12, marginLeft: 24, display: "block" }}
      >
        {names.join("、")}
      </Typography.Text>
    ) : null;

  return (
    <Modal
      title={`卸载「${record?.app_name || record?.ident || ""}」`}
      open={open}
      onCancel={onClose}
      onOk={handleOk}
      okText="确认卸载"
      cancelText="取消"
      okButtonProps={{ danger: true }}
      confirmLoading={loading}
      destroyOnHidden
      width={520}
    >
      <Spin spinning={loading}>
        {nonContainer ? (
          <Typography.Paragraph type="secondary" style={{ marginBottom: 12 }}>
            {isPackage
              ? "面板将停止并禁用包自带的 systemd 服务（systemctl disable --now），再用系统包管理器卸载软件包；包自带单元由包管理器清理，安装记录一并删除，应用目录默认保留。"
              : "面板将停止并禁用该应用的 systemd 服务（systemctl disable --now），删除单元文件与软链接，安装记录一并删除；应用目录默认保留。"}
          </Typography.Paragraph>
        ) : (
          <Typography.Paragraph type="secondary" style={{ marginBottom: 12 }}>
            面板将停止并删除该应用的容器（docker compose
            down），安装记录一并删除；数据卷与应用目录默认保留。
          </Typography.Paragraph>
        )}
        {preview && (
          <pre
            style={{
              whiteSpace: "pre-wrap",
              margin: 0,
              marginBottom: 12,
              padding: 12,
              maxHeight: 180,
              overflow: "auto",
              fontSize: 12,
              borderRadius: 8,
              // 动作预览使用玻璃表面色，随主题明暗切换（不硬编码色值）
              background: "var(--glass-bg-strong)",
            }}
          >
            {preview}
          </pre>
        )}
        <div style={{ display: "grid", gap: 8 }}>
          {!nonContainer && (
            <>
              <Checkbox
                checked={deleteVolumes}
                onChange={(e) => setDeleteVolumes(e.target.checked)}
              >
                同时删除 compose 声明的数据卷
              </Checkbox>
              <Checkbox
                checked={deleteImages}
                onChange={(e) => setDeleteImages(e.target.checked)}
              >
                同时删除应用镜像（仍被其他应用使用时自动保留，重装需重新拉取）
              </Checkbox>
            </>
          )}
          <Checkbox
            checked={removeDir}
            onChange={(e) => setRemoveDir(e.target.checked)}
          >
            同时删除应用目录（
            {nonContainer ? "含应用文件与数据" : "含编排文件与数据"}
            ，不可恢复）
          </Checkbox>
          <Checkbox
            checked={cleanupSites}
            disabled={!hasSites}
            onChange={(e) => {
              setCleanupSites(e.target.checked);
              if (!e.target.checked) {
                setCleanupUpstreams(false);
              }
            }}
          >
            删除关联网站（{hasSites ? `${related.sites.length} 个` : "无关联"}）
          </Checkbox>
          {cleanupSites && renderNames(related.sites)}
          <Checkbox
            checked={cleanupUpstreams}
            disabled={!upstreamsReady}
            onChange={(e) => {
              setCleanupUpstreams(e.target.checked);
              if (!e.target.checked) {
                setCleanupNodes(false);
              }
            }}
          >
            删除关联上游（
            {hasUpstreams ? `${related.upstreams.length} 个` : "无关联"}）
          </Checkbox>
          {cleanupUpstreams && renderNames(related.upstreams)}
          <Checkbox
            checked={cleanupNodes}
            disabled={!cleanupUpstreams || !hasNodes}
            onChange={(e) => setCleanupNodes(e.target.checked)}
          >
            删除关联后端节点（
            {hasNodes ? `${related.nodes.length} 个` : "无关联"}）
          </Checkbox>
          {cleanupNodes && renderNames(related.nodes)}
          <Checkbox
            checked={cleanupDatabases}
            disabled={related.databases.length === 0}
            onChange={(e) => setCleanupDatabases(e.target.checked)}
          >
            同步删除关联数据库（
            {related.databases.length > 0
              ? `${related.databases.length} 个，含专属账号，不可恢复`
              : "无关联"}
            ）
          </Checkbox>
          {cleanupDatabases && renderNames(related.databases)}
        </div>
      </Spin>
    </Modal>
  );
}
