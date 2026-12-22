/**
 * 编排删除确认对话框（自 ComposeTab 拆分）
 *
 * 容器总是清理（等效 docker compose stop + rm）；删除粒度按勾选决定：
 *  - 面板管理的编排：「删除编排配置文件」「删除编排目录（含数据）」「删除关联
 *    镜像」三个独立勾选，均默认不勾；
 *  - 外部导入的编排：仅「删除编排配置文件（目录内其他文件仍保留）」勾选，
 *    编排目录永不动；关联镜像同样可选删除。
 */
import { Checkbox } from "antd";
import { DeleteOutlined } from "@ant-design/icons";
import { deleteDockerCompose } from "@/api/container_compose";
import { appModal } from "@/utils/themeModal";
import { reportError } from "@/utils/error";
import type { DockerComposeItem } from "@/types/container/response";
import { message } from "antd";

export function confirmComposeDelete(
  project: DockerComposeItem,
  onDeleted: () => void,
) {
  const removeFiles = { current: false };
  const removeDir = { current: false };
  const removeImages = { current: false };
  appModal().confirm({
    title: `确认删除编排「${project.name}」？`,
    icon: <DeleteOutlined />,
    content: (
      <div>
        <p>
          面板将停止并删除该项目下所有容器（等效 docker compose stop + rm）。
        </p>
        {project.is_managed ? (
          <>
            <p>该编排由面板管理，可按需删除编排文件、编排目录与关联镜像。</p>
            <Checkbox
              defaultChecked={false}
              onChange={(e) => {
                removeFiles.current = e.target.checked;
              }}
            >
              同时删除编排配置文件
            </Checkbox>
            <Checkbox
              defaultChecked={false}
              onChange={(e) => {
                removeDir.current = e.target.checked;
              }}
            >
              同时删除编排目录（含数据，不可恢复）
            </Checkbox>
          </>
        ) : (
          <>
            <p>
              该编排为外部导入：仅清理容器，编排文件与目录内其他文件默认保留。
            </p>
            <Checkbox
              defaultChecked={false}
              onChange={(e) => {
                removeFiles.current = e.target.checked;
              }}
            >
              同时删除编排配置文件（目录内其他文件仍保留）
            </Checkbox>
          </>
        )}
        <Checkbox
          defaultChecked={false}
          onChange={(e) => {
            removeImages.current = e.target.checked;
          }}
        >
          同时删除关联镜像（仍被其他容器使用的自动保留）
        </Checkbox>
      </div>
    ),
    okText: "确认删除",
    okButtonProps: { danger: true },
    cancelText: "取消",
    onOk: async () => {
      try {
        await deleteDockerCompose(
          project.name,
          removeFiles.current,
          removeDir.current,
          removeImages.current,
          project.endpoint,
        );
        message.success("编排已删除");
        onDeleted();
      } catch (e) {
        message.error(reportError(e, "删除编排失败"));
      }
    },
  });
}
