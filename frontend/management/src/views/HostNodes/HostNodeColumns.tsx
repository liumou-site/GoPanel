/** 主机节点列表列定义 */
import { Button, Popconfirm, Space, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  AreaChartOutlined,
  CloudDownloadOutlined,
  CloudUploadOutlined,
  EditOutlined,
  SettingOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import type { HostNodeItem } from "@/types/host/response";
import { formatDateTime } from "@/utils/format";
import "./hostnodes.css";

interface ColumnHandlers {
  checking: boolean; /** 正在检查连通性状态（用于 loading） */
  upgrading: boolean; /** 正在下发升级指令（用于 loading） */
  onCheck: (r: HostNodeItem) => void; /** 检查节点连通性回调 */
  onPush: (r: HostNodeItem) => void; /** 推送配置回调 */
  onUpgrade: (r: HostNodeItem) => void; /** 升级该节点 Agent 回调 */
  onMonitor: (r: HostNodeItem) => void; /** 打开节点监控抽屉回调 */
  onJoinCommand: (r: HostNodeItem) => void; /** 打开注册命令弹窗回调 */
  onManage: (r: HostNodeItem) => void; /** 切换到该节点管理资源回调 */
  onEdit: (r: HostNodeItem) => void; /** 编辑节点回调 */
  onDelete: (r: HostNodeItem) => void; /** 删除节点回调 */
}

export function buildHostNodeColumns(
  h: ColumnHandlers,
): ColumnsType<HostNodeItem> {
  return [
    { title: "名称", dataIndex: "name", key: "name" },
    {
      title: "地址",
      dataIndex: "address",
      key: "address",
      render: (v: string) => <code>{v}</code>,
    },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      render: (v: string, r) => (
        <Tooltip
          title={
            r.last_check_at
              ? `最后检查: ${formatDateTime(r.last_check_at * 1000)}`
              : "尚未检查"
          }
        >
          <Tag
            className="hostnode-status-tag"
            color={
              v === "online" ? "green" : v === "offline" ? "red" : "default"
            }
          >
            {v === "online" ? "在线" : v === "offline" ? "离线" : "未知"}
          </Tag>
        </Tooltip>
      ),
    },
    {
      title: "令牌",
      dataIndex: "has_token",
      key: "has_token",
      render: (v: boolean) =>
        v ? <Tag color="blue">已签发</Tag> : <Tag color="orange">未签发</Tag>,
    },
    {
      title: "当前版本",
      dataIndex: "version",
      key: "version",
      render: (v: string) => v || "-",
    },
    {
      title: "可升级",
      key: "upgradable",
      width: 150,
      render: (_, r) => {
        // 未检查过（upgrade_check_at=0）与「已是最新」是两回事，不能合并展示
        if (!r.upgrade_check_at) {
          return <Tag>未检查</Tag>;
        }
        if (r.upgradable) {
          return (
            <Tag color="orange">可升级 → {r.latest_version || "新版本"}</Tag>
          );
        }
        return <Tag color="green">已是最新</Tag>;
      },
    },
    {
      title: "系统",
      key: "platform",
      render: (_, r) => (r.os ? `${r.os}/${r.arch}` : "-"),
    },
    {
      title: "操作",
      key: "actions",
      width: 560,
      render: (_, r) => {
        // 只有「在线且检查出可升级」才允许升级：离线节点下发必然超时，
        // 未检查过的节点更不能猜着升
        const canUpgrade = r.status === "online" && r.upgradable;
        return (
          <Space size={6} wrap>
            <Button
              size="small"
              icon={<AreaChartOutlined />}
              onClick={() => h.onMonitor(r)}
            >
              监控
            </Button>
            <Popconfirm
              title={`升级 ${r.name} 的 Agent？`}
              description="将在节点后台下载升级包，完成后自动重启面板（期间该节点短暂不可用）。"
              disabled={!canUpgrade}
              onConfirm={() => h.onUpgrade(r)}
            >
              <Tooltip
                title={
                  canUpgrade
                    ? undefined
                    : r.status !== "online"
                      ? "节点不在线"
                      : "该节点不可升级（先点「检查更新」或查看节点侧说明）"
                }
              >
                <Button
                  size="small"
                  icon={<CloudDownloadOutlined />}
                  loading={h.upgrading}
                  disabled={!canUpgrade}
                >
                  升级
                </Button>
              </Tooltip>
            </Popconfirm>
            <Button
              size="small"
              icon={<ThunderboltOutlined />}
              onClick={() => h.onJoinCommand(r)}
            >
              注册命令
            </Button>
            <Button
              size="small"
              type="primary"
              icon={<SettingOutlined />}
              onClick={() => h.onManage(r)}
            >
              管理资源
            </Button>
            <Button
              size="small"
              onClick={() => h.onCheck(r)}
              loading={h.checking}
            >
              检查
            </Button>
            <Button
              size="small"
              icon={<CloudUploadOutlined />}
              onClick={() => h.onPush(r)}
            >
              推送配置
            </Button>
            <Button
              size="small"
              icon={<EditOutlined />}
              onClick={() => h.onEdit(r)}
            >
              编辑
            </Button>
            <Popconfirm
              title="确认删除该节点？"
              onConfirm={() => h.onDelete(r)}
            >
              <Button size="small" danger>
                删除
              </Button>
            </Popconfirm>
          </Space>
        );
      },
    },
  ];
}
