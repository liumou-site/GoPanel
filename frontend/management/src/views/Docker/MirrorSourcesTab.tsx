/**
 * 镜像加速独立标签页：把「配置」Tab 里内嵌的镜像加速源卡片整体搬出，
 * 顶部用一句说明区分两种加速的生效口径，下方仍是完整的加速源能力卡片。
 */
import { Alert } from "antd";
import MirrorSourcesCard from "./MirrorSourcesCard";

export default function MirrorSourcesTab({
  onPanelMirrorChange,
}: {
  /** 面板加速地址变化（应用 / 清除后）时回传给 Docker 页，刷新标签上的绿色小标签 */
  onPanelMirrorChange?: (mirror: string) => void;
}) {
  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="面板加速：立即生效，不动 Docker 引擎；系统加速：写入 daemon.json 并重启 Docker 生效"
      />
      <MirrorSourcesCard onPanelMirrorChange={onPanelMirrorChange} />
    </div>
  );
}
