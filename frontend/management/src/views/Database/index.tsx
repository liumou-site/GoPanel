/** 数据库管理页：监控 / 实例管理 / MySQL / PostgreSQL / Redis / MongoDB */
import { useEffect } from "react";
import { Tabs } from "antd";
import PageTitle from "@/components/PageTitle";
import { useNode } from "@/context/NodeContext";
import InstancesTab from "./InstancesTab";
import MonitorTab from "./MonitorTab";
import MysqlTab from "./MysqlTab";
import PgTab from "./PgTab";
import RedisTab from "./RedisTab";
import MongoTab from "./MongoTab";
import "./database.css";

export default function ManagerDatabase() {
  const { isAll } = useNode();
  // 页面挂载标记：排查"页面无法显示"时先确认本日志是否出现
  // （未出现 = 路由/渲染层问题；出现 = 页面内部接口或子组件问题）
  useEffect(() => {
    console.info("[GoPanel][Database] 数据库管理页挂载", {
      hash: window.location.hash,
      time: new Date().toISOString(),
    });
  }, []);

  return (
    <div>
      <PageTitle title="数据库管理" />
      {isAll && (
        <div className="db-page-scope-hint">
          综合视图下只有「监控」汇总全部节点；实例管理与各类型库管理作用于主节点，
          改动前请先在右上角切换到具体节点。
        </div>
      )}
      <Tabs
        items={[
          { key: "monitor", label: "监控", children: <MonitorTab /> },
          { key: "instances", label: "实例管理", children: <InstancesTab /> },
          { key: "mysql", label: "MySQL / MariaDB", children: <MysqlTab /> },
          { key: "pg", label: "PostgreSQL", children: <PgTab /> },
          { key: "redis", label: "Redis / Valkey", children: <RedisTab /> },
          { key: "mongo", label: "MongoDB", children: <MongoTab /> },
        ]}
      />
    </div>
  );
}
