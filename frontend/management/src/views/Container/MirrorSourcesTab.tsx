/**
 * 镜像加速独立标签页：把「配置」Tab 里内嵌的镜像加速源卡片整体搬出，
 * 顶部用一句说明区分两种加速的生效口径，下方仍是完整的加速源能力卡片。
 */
import { Alert } from "antd";
import MirrorSourcesCard from "./MirrorSourcesCard";

export default function MirrorSourcesTab({
  onPanelMirrorChange,
  dockerOnly = true,
}: {
  /** 面板加速地址变化（应用 / 清除后）时回传给 Docker 页，刷新标签上的绿色小标签 */
  onPanelMirrorChange?: (mirror: string) => void;
  /** 是否允许写入 Docker daemon.json（Kiri 模式下仅保留面板加速） */
  dockerOnly?: boolean;
}) {
  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        title={
          dockerOnly
            ? "面板加速：立即生效，不动 Docker 引擎；系统加速：写入 daemon.json 并重启 Docker 生效"
            : "当前为 Kiri 引擎：面板加速可正常使用；引擎级镜像源请在「配置」Tab 中修改（自动热加载）"
        }
      />
      <MirrorSourcesCard
        onPanelMirrorChange={onPanelMirrorChange}
        dockerOnly={dockerOnly}
      />
    </div>
  );
}
