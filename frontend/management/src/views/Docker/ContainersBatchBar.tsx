/** 容器列表多选后的批量操作栏：启动 / 停止 / 重启 / 批量删除（后台任务）/ 取消选择 */
import { Button, Popconfirm, Space } from "antd";
import { ReloadOutlined, StopOutlined } from "@ant-design/icons";

interface Props {
  /** 已选容器数 */
  count: number;
  /** 对选中容器执行 start / stop / restart */
  onBatchAction: (action: "start" | "stop" | "restart") => void;
  /** 批量删除（创建后台任务，进度弹窗 / 任务中心查看） */
  onBatchRemove: () => void;
  /** 清空选择 */
  onClear: () => void;
}

export default function ContainersBatchBar({
  count,
  onBatchAction,
  onBatchRemove,
  onClear,
}: Props) {
  return (
    <div className="docker-batch-bar">
      <Space>
        <span>已选 {count} 项</span>
        <Button size="small" onClick={() => onBatchAction("start")}>
          启动
        </Button>
        <Button size="small" onClick={() => onBatchAction("stop")}>
          停止
        </Button>
        <Button
          size="small"
          icon={<ReloadOutlined />}
          onClick={() => onBatchAction("restart")}
        >
          重启
        </Button>
        <Popconfirm
          title={`确认删除选中的 ${count} 个容器？`}
          description="将创建后台删除任务，可在任务中心查看进度"
          onConfirm={onBatchRemove}
        >
          <Button size="small" danger icon={<StopOutlined />}>
            批量删除
          </Button>
        </Popconfirm>
        <Button size="small" onClick={onClear}>
          取消选择
        </Button>
      </Space>
    </div>
  );
}
