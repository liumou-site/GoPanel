/**
 * 系统升级
 *
 * 两种升级途径（同一区域内左右切割展示）：
 *  1. 在线检查更新（对应 GO 后端 backend/service/upgrade）：
 *     检测新版本 → 展示更新内容 → 下载升级包 → 重启面板生效
 *  2. 手动上传升级包：上传 .tar.gz（与在线下载的发布附件同构）由后端解包替换
 *
 * 回滚同样按左右切割与升级面板成对展示；数据备份/恢复已并入「导入导出」
 * 菜单（全量档），这里不再重复提供入口。
 */
import { useState } from "react";
import { Card, Space } from "antd";
import PageTitle from "@/components/PageTitle";
import UpgradeModal from "@/views/Dashboard/UpgradeModal";
import { useUpgrade } from "@/hooks/useUpgrade";
import UpgradeCheckPanel from "./UpgradeCheckPanel";
import UpgradeUploadPanel from "./UpgradeUploadPanel";
import UpgradeAutoPanel from "./UpgradeAutoPanel";
import UpgradeRecordPanel from "./UpgradeRecordPanel";
import RollbackPanel from "./RollbackPanel";
import "./upgrade.css";

export default function ManagerUpgrade() {
  const upgrade = useUpgrade();
  const [modalOpen, setModalOpen] = useState(false);

  return (
    <div>
      <PageTitle title="系统升级" />
      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        <Card>
          <div className="upgrade-split">
            <UpgradeCheckPanel
              info={upgrade.info}
              checking={upgrade.checking}
              channel={upgrade.channel}
              changing={upgrade.changing}
              onCheck={upgrade.check}
              onChangeChannel={upgrade.changeChannel}
              onShowDetail={() => setModalOpen(true)}
            />
            <UpgradeUploadPanel
              file={upgrade.file}
              loading={upgrade.uploading}
              progress={upgrade.progress}
              checksum={upgrade.checksum}
              onFileChange={upgrade.setFile}
              onChecksumChange={upgrade.setChecksum}
              onUpload={upgrade.upload}
            />
          </div>
        </Card>
        <Card>
          <UpgradeAutoPanel />
        </Card>
        <Card>
          <RollbackPanel />
        </Card>
        <Card>
          <UpgradeRecordPanel />
        </Card>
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
