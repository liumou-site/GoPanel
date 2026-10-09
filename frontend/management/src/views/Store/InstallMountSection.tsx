/**
 * 安装向导第 1 步的「挂载配置」：
 *  - 宿主机路径以应用声明的默认值回填，允许用户修改；
 *  - 容器内路径由应用声明，只读展示；
 *  - 支持新增额外挂载（容器路径自行填写），并可逐行设置属主 / 属组 / 只读；
 *  - 面板会以 mkdir -p 语义创建宿主机目录并调整属主（无需提前创建），
 *    只读挂载会同步改写编排文件对应卷条目（容器内不可写）。
 */
import { Button, Checkbox, Input, Space, Tooltip, Typography } from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";

/** 挂载配置行（fromSpec=true 表示来自应用 [[volumes]] 声明，容器路径只读） */
export interface MountInputRow {
  host: string;
  container: string;
  uid: string;
  gid: string;
  read_only: boolean;
  fromSpec: boolean;
}

interface InstallMountSectionProps {
  rows: MountInputRow[];
  onChange: (rows: MountInputRow[]) => void;
}

export default function InstallMountSection({
  rows,
  onChange,
}: InstallMountSectionProps) {
  const update = (idx: number, patch: Partial<MountInputRow>) => {
    const next = [...rows];
    next[idx] = { ...next[idx], ...patch };
    onChange(next);
  };

  return (
    <div style={{ marginTop: 16 }}>
      <div className="store-form-group">挂载配置</div>
      <Typography.Text
        type="secondary"
        style={{ display: "block", marginBottom: 8 }}
      >
        宿主机路径默认取应用声明，可修改；容器内路径由应用声明（只读）。可新增
        额外挂载并设置属主 / 属组（数字 ID 或英文名称，不含特殊符号）与只读；
        面板会创建宿主机目录（mkdir -p）并按 uid:gid 调整属主；应用声明了配置
        初始化的挂载，宿主机缺失时会自动从容器复制默认配置，无需提前创建文件。
      </Typography.Text>
      {rows.length === 0 ? (
        <Typography.Text
          type="secondary"
          style={{ display: "block", marginBottom: 8 }}
        >
          该应用未声明卷挂载，需要时点击下方「添加挂载」自行添加。
        </Typography.Text>
      ) : null}
      {rows.map((row, idx) => (
        <Space
          key={`${row.fromSpec ? "spec" : "extra"}-${idx}`}
          style={{ display: "flex", marginBottom: 4 }}
          align="baseline"
        >
          <Tooltip title="宿主机路径（相对应用目录或绝对路径）">
            <Input
              style={{ width: 220 }}
              placeholder="例：./data 或 /srv/app/data"
              value={row.host}
              onChange={(e) => update(idx, { host: e.target.value })}
            />
          </Tooltip>
          <Tooltip title="容器内路径（应用声明项只读）">
            <Input
              style={{ width: 200 }}
              placeholder="例：/app/data"
              value={row.container}
              readOnly={row.fromSpec}
              disabled={row.fromSpec}
              onChange={(e) => update(idx, { container: e.target.value })}
            />
          </Tooltip>
          <Tooltip title="属主：数字 uid 或英文用户名（仅数字与英文，不含特殊符号）">
            <Input
              style={{ width: 110 }}
              placeholder="属主 uid/名称"
              value={row.uid}
              onChange={(e) => update(idx, { uid: e.target.value })}
            />
          </Tooltip>
          <Tooltip title="属组：数字 gid 或英文组名（留空取属主）">
            <Input
              style={{ width: 110 }}
              placeholder="属组 gid/名称"
              value={row.gid}
              onChange={(e) => update(idx, { gid: e.target.value })}
            />
          </Tooltip>
          <Tooltip title="只读挂载：容器内不可写（缺省可读写，需显式勾选开启）">
            <Checkbox
              checked={row.read_only}
              onChange={(e) => update(idx, { read_only: e.target.checked })}
            >
              只读
            </Checkbox>
          </Tooltip>
          {!row.fromSpec ? (
            <Button
              size="small"
              type="text"
              danger
              icon={<DeleteOutlined />}
              onClick={() => onChange(rows.filter((_, i) => i !== idx))}
            />
          ) : null}
        </Space>
      ))}
      <Button
        size="small"
        icon={<PlusOutlined />}
        style={{ marginTop: 4 }}
        onClick={() =>
          onChange([
            ...rows,
            {
              host: "",
              container: "",
              uid: "",
              gid: "",
              read_only: false,
              fromSpec: false,
            },
          ])
        }
      >
        添加挂载
      </Button>
    </div>
  );
}
