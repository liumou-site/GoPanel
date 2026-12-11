/** 容器页的 LXC 创建入口：先选镜像，再进入预检 → 创建 → 启动确认流程。
 *
 * LXC 没有 Docker 那种 image pull 语义，创建必须挂一个模板镜像，所以这里
 * 比 Docker 的创建弹窗多一步「选择镜像」。没有可用镜像时给出前往镜像页的
 * 指引，而不是让用户点开一个空表单。
 */
import { useEffect, useMemo, useState } from "react";
import { Alert, Button, Modal, Select, Space, message } from "antd";
import { getLXCImages } from "@/api/lxc_image";
import type { LXCImageEntry } from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";
import { LXCCreateModal } from "./LXCCreateModal";

/** 下拉项文案：远程缓存显示发行版/版本/架构，本地模板显示归档文件名。 */
function imageLabel(row: LXCImageEntry) {
  const detail =
    row.source === "local"
      ? row.file || row.id
      : `${row.dist} / ${row.release} / ${row.arch}`;
  return `${row.name} · ${detail}`;
}

export function LXCCreateEntry({
  open,
  onClose,
  onDone,
  onGoImages,
}: {
  open: boolean;
  onClose: () => void;
  /** 创建成功后刷新容器列表 */
  onDone: () => void;
  /** 没有镜像时的跳转指引（切到镜像 Tab） */
  onGoImages?: () => void;
}) {
  const [rows, setRows] = useState<LXCImageEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [imageId, setImageId] = useState<string>();
  /** 已选定镜像：非空即进入创建流程弹窗 */
  const [image, setImage] = useState<LXCImageEntry | null>(null);

  useEffect(() => {
    if (!open) return;
    setImageId(undefined);
    setLoading(true);
    getLXCImages()
      .then(setRows)
      .catch((err) => message.error(reportError(err, "加载 LXC 镜像失败")))
      .finally(() => setLoading(false));
  }, [open]);

  const options = useMemo(
    () => rows.map((row) => ({ value: row.id, label: imageLabel(row) })),
    [rows],
  );

  const pick = () => {
    const next = rows.find((row) => row.id === imageId);
    if (!next) return;
    onClose();
    setImage(next);
  };

  return (
    <>
      <Modal
        open={open}
        title="创建 LXC 容器 · 选择镜像"
        okText="下一步"
        cancelText="取消"
        confirmLoading={loading}
        okButtonProps={{ disabled: !imageId }}
        onOk={pick}
        onCancel={onClose}
        destroyOnHidden
      >
        {rows.length === 0 && !loading ? (
          <Alert
            type="warning"
            showIcon
            message="还没有可用的 LXC 镜像"
            description={
              <Space direction="vertical" size={8}>
                <span>
                  请先在「镜像」页拉取远程模板或上传本地 rootfs
                  归档，再回来创建容器。
                </span>
                {onGoImages ? (
                  <Button
                    size="small"
                    onClick={() => {
                      onClose();
                      onGoImages();
                    }}
                  >
                    去镜像页准备镜像
                  </Button>
                ) : null}
              </Space>
            }
          />
        ) : (
          <Space direction="vertical" size={8} style={{ width: "100%" }}>
            <Select
              showSearch
              optionFilterProp="label"
              style={{ width: "100%" }}
              placeholder="选择要创建容器的镜像"
              loading={loading}
              value={imageId}
              onChange={(value: string) => setImageId(value)}
              options={options}
            />
            <span className="text-secondary">
              远程缓存与本地模板都可直接创建；首次使用远程镜像会先下载模板，耗时取决于网络。
            </span>
          </Space>
        )}
      </Modal>
      <LXCCreateModal
        image={image}
        onClose={() => setImage(null)}
        onDone={onDone}
      />
    </>
  );
}
