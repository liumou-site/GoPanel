/**
 * 系统升级
 *
 * 两种升级途径：
 *  1. 在线检查更新（对应 GO 后端 backend/service/upgrade）：
 *     检测新版本 → 展示更新内容 → 下载升级包 → 重启面板生效
 *  2. 手动上传升级包：上传 .tar.gz（与在线下载的发布附件同构）由后端解包替换
 */
import { useState } from "react";
import { Space } from "antd";
import PageTitle from "@/components/PageTitle";
import UpgradeModal from "@/views/Dashboard/UpgradeModal";
import { useUpgrade } from "@/hooks/useUpgrade";
import UpgradeCheckCard from "./UpgradeCheckCard";
import UpgradeUploadCard from "./UpgradeUploadCard";
import RollbackCard from "./RollbackCard";
import BackupCard from "./BackupCard";

export default function ManagerUpgrade() {
  const upgrade = useUpgrade();
  const [modalOpen, setModalOpen] = useState(false);

  return (
    <div>
      <PageTitle title="系统升级" />
      <Space direction="vertical" size={16} style={{ width: "100%" }}>
        <UpgradeCheckCard
          info={upgrade.info}
          checking={upgrade.checking}
          channel={upgrade.channel}
          changing={upgrade.changing}
          onCheck={upgrade.check}
          onChangeChannel={upgrade.changeChannel}
          onShowDetail={() => setModalOpen(true)}
        />
        <UpgradeUploadCard
          file={upgrade.file}
          loading={upgrade.uploading}
          progress={upgrade.progress}
          checksum={upgrade.checksum}
          onFileChange={upgrade.setFile}
          onChecksumChange={upgrade.setChecksum}
          onUpload={upgrade.upload}
        />
        <RollbackCard />
        <BackupCard />
      </Space>
      <UpgradeModal
        open={modalOpen}
        onClose={() => {
          setModalOpen(false);
          // 关闭后刷新一次状态（可能已完成下载）
          upgrade.refreshSilently();
        }}
      />
    </div>
  );
}
