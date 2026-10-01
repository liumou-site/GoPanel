/**
 * 文件管理工具栏：导航 + 新建 + 批量操作 + 上传
 *
 * 只负责渲染与事件上抛，具体业务在 index.tsx（页面）与各弹窗组件中。
 */
import { Button, Checkbox, Input, Space, Tooltip, Upload } from "antd";
import {
  ArrowUpOutlined,
  FolderAddOutlined,
  DeleteOutlined,
  DownloadOutlined,
  EditOutlined,
  FileAddOutlined,
  FileZipOutlined,
  FolderOpenOutlined,
  ReloadOutlined,
  SnippetsOutlined,
  SwapOutlined,
} from "@ant-design/icons";
import type { UploadProps } from "antd";
import type { FileEntry } from "@/types/file";

interface Props {
  dirName: string; /** 当前目录名称（必填） */
  parentPath: string; /** 上级目录路径（必填，空串为根目录） */
  selected: FileEntry[]; /** 当前选中的文件条目（必填） */
  showHidden: boolean; /** 是否显示隐藏文件（必填） */
  loading: boolean; /** 加载中状态（必填） */
  onToggleHidden: (value: boolean) => void; /** 切换显示隐藏文件回调（必填） */
  onSearch: (keyword: string) => void; /** 搜索回调（必填） */
  onGoParent: () => void; /** 跳转上级目录回调（必填） */
  onRefresh: () => void; /** 刷新目录回调（必填） */
  onMkdir: () => void; /** 新建目录回调（必填） */
  onCreateFile: () => void; /** 新建文件回调（必填） */
  onRename: () => void; /** 重命名回调（必填） */
  onCompress: () => void; /** 压缩回调（必填） */
  onExtract: () => void; /** 解压回调（必填） */
  onCopy: () => void; /** 复制回调（必填） */
  onMove: () => void; /** 移动回调（必填） */
  onDownload: () => void; /** 下载回调（必填） */
  onDelete: () => void; /** 删除回调（必填） */
  onUpload: UploadProps["customRequest"]; /** 自定义上传请求回调（必填） */
}

export default function FileToolbar(props: Props) {
  const { selected } = props;
  const hasSelection = selected.length > 0;
  const singleArchive =
    selected.length === 1 &&
    selected[0].kind === "file" &&
    selected[0].is_archive;

  return (
    <div className="fm-toolbar">
      <Space wrap>
        <Button
          size="small"
          icon={<ArrowUpOutlined />}
          disabled={props.parentPath === ""}
          onClick={props.onGoParent}
        >
          上级
        </Button>
        <Button
          size="small"
          icon={<FolderOpenOutlined />}
          disabled
          title="当前目录"
        >
          {props.dirName}
        </Button>
        <Button
          size="small"
          icon={<ReloadOutlined />}
          loading={props.loading}
          onClick={props.onRefresh}
        />
      </Space>
      <Space wrap>
        <Button
          size="small"
          icon={<FolderAddOutlined />}
          onClick={props.onMkdir}
        >
          新建目录
        </Button>
        <Button
          size="small"
          icon={<FileAddOutlined />}
          onClick={props.onCreateFile}
        >
          新建文件
        </Button>
        <Upload multiple showUploadList={false} customRequest={props.onUpload}>
          <Button size="small" type="primary">
            上传
          </Button>
        </Upload>
      </Space>
      <Space wrap>
        <Button
          size="small"
          icon={<EditOutlined />}
          disabled={selected.length !== 1}
          onClick={props.onRename}
        >
          重命名
        </Button>
        <Button
          size="small"
          icon={<DownloadOutlined />}
          disabled={!hasSelection}
          onClick={props.onDownload}
        >
          下载
        </Button>
        <Button
          size="small"
          icon={<SnippetsOutlined />}
          disabled={!hasSelection}
          onClick={props.onCompress}
        >
          压缩
        </Button>
        <Tooltip title="仅支持对压缩包单选解压">
          <Button
            size="small"
            icon={<FileZipOutlined />}
            disabled={!singleArchive}
            onClick={props.onExtract}
          >
            解压
          </Button>
        </Tooltip>
        <Button
          size="small"
          icon={<SnippetsOutlined />}
          disabled={!hasSelection}
          onClick={props.onCopy}
        >
          复制
        </Button>
        <Button
          size="small"
          icon={<SwapOutlined />}
          disabled={!hasSelection}
          onClick={props.onMove}
        >
          移动
        </Button>
        <Button
          size="small"
          danger
          icon={<DeleteOutlined />}
          disabled={!hasSelection}
          onClick={props.onDelete}
        >
          删除
        </Button>
      </Space>
      <Space>
        <Input.Search
          size="small"
          placeholder="搜索当前目录"
          allowClear
          onSearch={props.onSearch}
          style={{ width: 180 }}
        />
        <Checkbox
          checked={props.showHidden}
          onChange={(e) => props.onToggleHidden(e.target.checked)}
        >
          显示隐藏文件
        </Checkbox>
      </Space>
    </div>
  );
}
