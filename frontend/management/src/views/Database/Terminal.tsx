/**
 * 数据库实例 Web 终端（新标签页全屏）
 *
 * 组合层：WS 生命周期交给 useDatabaseTerminal，工具栏 / 快捷命令 / 状态条
 * 各自独立。参考 1Panel 的「数据库 → 终端」：切换实例、切换库、快捷命令、
 * 会话输出回放与断线自动重连，凭据仍由面板自动登录。
 */
import { useEffect, useState } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import { Button } from "antd";
import { createDatabaseTerminalTicket } from "@/api/database";
import { reportError } from "@/utils/error";
import { useDatabaseTerminal } from "./terminal/useDatabaseTerminal";
import TerminalToolbar from "./terminal/TerminalToolbar";
import QuickCommandPanel from "./terminal/QuickCommandPanel";
import "./terminal/terminal.css";

export default function DatabaseTerminal() {
  const { id } = useParams<{ id: string }>();
  const [searchParams] = useSearchParams();
  const [ticket, setTicket] = useState(searchParams.get("ticket") || "");
  const [name, setName] = useState(searchParams.get("name") || "");
  const [cli, setCli] = useState(searchParams.get("cli") || "");
  const [dbType, setDbType] = useState(searchParams.get("type") || "mysql");
  const [instanceId, setInstanceId] = useState(id || "");
  const [commandsOpen, setCommandsOpen] = useState(false);
  const [bootError, setBootError] = useState("");

  // 刷新标签页时旧票据已被核销：自动重新签一张，不必回实例列表再点一次
  useEffect(() => {
    if (ticket || !instanceId) return;
    createDatabaseTerminalTicket(instanceId)
      .then((t) => {
        setTicket(t.ticket);
        setName(t.name);
        setCli(t.cli);
        setDbType(t.type);
      })
      .catch((err) => setBootError(reportError(err, "签发终端票据失败")));
  }, [ticket, instanceId]);

  const {
    containerRef,
    state,
    errorMsg,
    sessionId,
    reconnect,
    sendText,
    switchInstance,
  } = useDatabaseTerminal(instanceId, ticket);

  const onSwitchInstance = async (uuid: string) => {
    if (uuid === instanceId) return;
    try {
      const t = await switchInstance(uuid);
      setInstanceId(uuid);
      setName(t.name);
      setCli(t.cli);
      setDbType(t.type);
      // 注意：不要 setTicket —— hook 的 effect 以票据为依赖，切换实例的连接
      // 已由 switchInstance 建立，替换票据会导致终端被重建两次。
      // 同步 URL（replaceState 不触发 hashchange，避免组件重新挂载）
      const base = import.meta.env.BASE_URL || "/";
      const query = new URLSearchParams({
        ticket: t.ticket,
        name: t.name,
        type: t.type,
      });
      if (t.cli) query.set("cli", t.cli);
      window.history.replaceState(
        null,
        "",
        `${location.origin}${base}#/database/terminal/${encodeURIComponent(uuid)}?${query.toString()}`,
      );
    } catch (err) {
      setBootError(reportError(err, "切换实例失败"));
    }
  };

  const message = bootError || errorMsg;

  return (
    <div className="db-term-page">
      <TerminalToolbar
        instanceId={instanceId}
        name={name}
        cli={cli}
        dbType={dbType}
        state={state}
        sessionId={sessionId}
        onSwitchInstance={onSwitchInstance}
        onInject={sendText}
        onReconnect={reconnect}
        onOpenCommands={() => setCommandsOpen(true)}
      />
      {(state === "error" || bootError) && message && (
        <div className="db-term-error">
          {message}
          <Button size="small" style={{ marginLeft: 12 }} onClick={reconnect}>
            重新连接
          </Button>
        </div>
      )}
      <div className="db-term-stage">
        <div ref={containerRef} className="db-term-body" />
      </div>
      <QuickCommandPanel
        open={commandsOpen}
        onClose={() => setCommandsOpen(false)}
        dbType={dbType}
        onInject={(text) => {
          sendText(text);
          setCommandsOpen(false);
        }}
      />
    </div>
  );
}
