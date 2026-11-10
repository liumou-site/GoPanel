/** 数据库管理页：实例管理 / MySQL / PostgreSQL / Redis / MongoDB */
import { useEffect } from "react";
import { Tabs } from "antd";
import PageTitle from "@/components/PageTitle";
import InstancesTab from "./InstancesTab";
import MysqlTab from "./MysqlTab";
import PgTab from "./PgTab";
import RedisTab from "./RedisTab";
import MongoTab from "./MongoTab";
import "./database.css";

export default function ManagerDatabase() {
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
      <Tabs
        items={[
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
