/** 自动化部署页：runner-go 接入（免源码镜像更新接收端）+ 应用自动更新 */
import { Col, Row } from "antd";
import PageTitle from "@/components/PageTitle";
import RunnerLinkPanel from "./RunnerLinkPanel";
import StoreAutoUpdatePanel from "./StoreAutoUpdatePanel";
import UpdateRecordsPanel from "./UpdateRecordsPanel";

export default function AutomationIndex() {
  return (
    <div>
      <PageTitle title="自动化部署" />
      <Row gutter={[16, 16]}>
        <Col span={24}>
          <RunnerLinkPanel />
        </Col>
        <Col span={24}>
          <StoreAutoUpdatePanel />
        </Col>
        <Col span={24}>
          <UpdateRecordsPanel />
        </Col>
      </Row>
    </div>
  );
}
