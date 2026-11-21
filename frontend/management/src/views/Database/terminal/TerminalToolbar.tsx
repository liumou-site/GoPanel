/** 终端工具栏：实例/库切换、连接状态、会话标识与快捷入口 */
import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Button, Select, Tag, Tooltip } from "antd";
import {
  CodeOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import { listDatabaseOptions, listTerminalDatabases } from "@/api/database";
import type { DatabaseOption } from "@/types/database/response";
import type { DatabaseTerminalState } from "./useDatabaseTerminal";
import { buildSwitchDatabaseCommand } from "./terminalCommands";

const STATE_LABEL: Record<DatabaseTerminalState, string> = {
  connecting: "连接中",
  connected: "已连接",
  reconnecting: "重连中",
  closed: "已断开",
  error: "连接失败",
};

interface Props {
  instanceId: string;
  name: string;
  cli: string;
  dbType: string;
  state: DatabaseTerminalState;
  sessionId: string;
  onSwitchInstance: (uuid: string) => void;
  onInject: (text: string) => void;
  onReconnect: () => void;
  onOpenCommands: () => void;
}

export default function TerminalToolbar({
  instanceId,
  name,
  cli,
  dbType,
  state,
  sessionId,
  onSwitchInstance,
  onInject,
  onReconnect,
  onOpenCommands,
}: Props) {
  const [instances, setInstances] = useState<DatabaseOption[]>([]);
  const [databases, setDatabases] = useState<string[]>([]);
  const [selectedDb, setSelectedDb] = useState<string | undefined>();

  useEffect(() => {
    listDatabaseOptions()
      .then(setInstances)
      .catch(() => setInstances([]));
  }, []);

  const loadDatabases = useCallback(() => {
    setSelectedDb(undefined);
    listTerminalDatabases(instanceId)
      .then(setDatabases)
      .catch(() => setDatabases([])); // 实例暂不可达时下拉留空，不影响终端
  }, [instanceId]);

  useEffect(() => {
    loadDatabases();
  }, [loadDatabases]);

  const switchDatabase = (db: string) => {
    const cmd = buildSwitchDatabaseCommand(dbType, db);
    if (!cmd) return;
    setSelectedDb(db);
    onInject(cmd);
  };

  return (
    <div className="db-term-toolbar">
      <span className="db-term-title">
        <span className="db-term-gradient">{name || "数据库终端"}</span>
      </span>
      <Tag color="blue" style={{ margin: 0 }}>
        {dbType}
      </Tag>

      <Tooltip title="切换到其它已纳管实例（会重新建立连接）">
        <Select
          size="small"
          showSearch={{ optionFilterProp: "label" }}
          style={{ width: 190 }}
          value={instanceId}
          placeholder="切换实例"
          onChange={onSwitchInstance}
          options={instances.map((it) => ({
            value: it.uuid,
            label: `${it.name}（${it.type}）`,
          }))}
        />
      </Tooltip>

      <Tooltip title="切换库：注入对应 CLI 命令，不重建终端会话">
        <Select
          size="small"
          showSearch
          allowClear
          style={{ width: 170 }}
          value={selectedDb}
          placeholder={databases.length ? "切换库" : "暂无库数据"}
          onChange={(v) => v && switchDatabase(v)}
          options={databases.map((db) => ({ value: db, label: db }))}
        />
      </Tooltip>

      <span className={`db-term-state state-${state}`}>
        <i className="db-term-state-dot" />
        {STATE_LABEL[state]}
      </span>

      {sessionId && (
        <Tooltip title={`会话 ${sessionId}（断线后自动附着并回放输出）`}>
          <span className="db-term-session-id">{sessionId.slice(0, 8)}</span>
        </Tooltip>
      )}

      <Button
        size="small"
        icon={<ThunderboltOutlined />}
        onClick={onOpenCommands}
      >
        快捷命令
      </Button>
      <Button size="small" icon={<ReloadOutlined />} onClick={onReconnect}>
        重连
      </Button>
      {cli && (
        <Tooltip title={`自动登录客户端：${cli}`}>
          <CodeOutlined style={{ color: "var(--text-3)", fontSize: 13 }} />
        </Tooltip>
      )}
      <Link className="db-term-back" to="/manager/database">
        返回数据库
      </Link>
    </div>
  );
}
