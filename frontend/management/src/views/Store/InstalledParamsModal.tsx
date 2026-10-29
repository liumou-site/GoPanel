/** 已安装应用「安装参数」弹窗：展示安装时写入 .env 的参数变量（键值只读）。
 *  值来自已安装接口随记录返回的 vars 快照（安装 / 编辑保存时同步）；
 *  老记录未落快照时按只读 .env 兜底，再没有就提示去「编辑变量」。
 *  值可能含端口密码等敏感信息，默认打码，可点击显隐。 */
import { Alert, Button, Empty, Modal, Spin, Tag, Tooltip } from "antd";
import { EyeInvisibleOutlined, EyeOutlined } from "@ant-design/icons";
import { useEffect, useState } from "react";
import { getStoreInstalledEnv } from "@/api/store";
import type { StoreInstalledItem } from "@/types/store/response";
import { parseEnvPairs } from "./installedParams";
import "./storeParams.css";

interface Props {
  /** 展示的应用（null 表示弹窗关闭） */
  item: StoreInstalledItem | null;
  onClose: () => void;
}

export default function InstalledParamsModal({ item, onClose }: Props) {
  const [rows, setRows] = useState<Array<{ key: string; value: string }>>([]);
  const [source, setSource] = useState("");
  const [loading, setLoading] = useState(false);
  const [shown, setShown] = useState(false);

  useEffect(() => {
    if (!item) {
      return;
    }
    setShown(false);
    // 记录里的 vars 快照优先；为空（老记录）时读只读 .env 兜底
    const snapshot = parseEnvPairs(item.vars || "");
    if (snapshot.length > 0) {
      setRows(snapshot);
      setSource(".env（安装 / 编辑时落盘的变量快照）");
      return;
    }
    setRows([]);
    setSource("");
    setLoading(true);
    getStoreInstalledEnv(item.id)
      .then((env) => {
        setRows(parseEnvPairs(env.content || ""));
        setSource(env.env_file);
      })
      .catch((err) => console.error("读取安装参数变量失败", err))
      .finally(() => setLoading(false));
  }, [item]);

  return (
    <Modal
      open={!!item}
      title={`安装参数：${item?.app_name || item?.ident || ""}`}
      width={640}
      footer={
        <Button type="primary" onClick={onClose}>
          关闭
        </Button>
      }
      onCancel={onClose}
      destroyOnHidden
    >
      <Spin spinning={loading}>
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message="安装时写入的变量（KEY=VALUE）"
          description={
            source
              ? `取值来源：${source}。修改请到「详情 → 编辑变量」，二进制应用保存后自动重启生效。`
              : "变量用于渲染编排模板与容器运行环境；修改请到「详情 → 编辑变量」。"
          }
        />
        {rows.length === 0 ? (
          <Empty
            description={
              loading ? "读取中…" : "未记录安装参数（应用可能未声明可配置参数）"
            }
          />
        ) : (
          <div className="store-params-list">
            {rows.map((row) => (
              <div className="store-params-row" key={row.key}>
                <span className="store-params-key" title={row.key}>
                  {row.key}
                </span>
                <span className="store-params-value">
                  {shown ? row.value || "-" : maskValue(row.value)}
                </span>
              </div>
            ))}
          </div>
        )}
      </Spin>
      {rows.length > 0 ? (
        <div className="store-params-foot">
          <Tag>{rows.length} 项</Tag>
          <Tooltip
            title={shown ? "隐藏取值" : "显示取值（可能含密码等敏感信息）"}
          >
            <Button
              size="small"
              type="link"
              icon={shown ? <EyeInvisibleOutlined /> : <EyeOutlined />}
              onClick={() => setShown((v) => !v)}
            >
              {shown ? "隐藏取值" : "显示取值"}
            </Button>
          </Tooltip>
        </div>
      ) : null}
    </Modal>
  );
}

/** 取值打码：保留首尾各 1 个字符，短值整体打码 */
function maskValue(value: string) {
  if (!value) {
    return "-";
  }
  if (value.length <= 4) {
    return "****";
  }
  return `${value.slice(0, 1)}****${value.slice(-1)}`;
}
