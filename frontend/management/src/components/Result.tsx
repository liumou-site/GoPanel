import { Button, Result as AntdResult } from "antd";
import { useNavigate } from "react-router-dom";

interface ResultPageProps {
  status: "403" | "404" | "500"; /** 错误状态码（必填） */
}

const configMap = {
  "403": { title: "403", subTitle: "抱歉，您没有权限访问此页面。" },
  "404": { title: "404", subTitle: "抱歉，您访问的页面不存在。" },
  "500": { title: "500", subTitle: "抱歉，服务器出错了。" },
};

export default function ResultPage({ status }: ResultPageProps) {
  const navigate = useNavigate();
  const config = configMap[status];
  return (
    <AntdResult
      status={status}
      title={config.title}
      subTitle={config.subTitle}
      extra={
        <Button type="primary" onClick={() => navigate("/dashboard/index")}>
          返回首页
        </Button>
      }
    />
  );
}
