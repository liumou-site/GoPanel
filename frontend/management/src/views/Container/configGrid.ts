/**
 * Docker 配置表单的栅格契约。
 *
 * 「常用配置 / IPv6 / 高级配置」三个区块共用这一份列宽，不再各写各的 span ——
 * 之前同一个表单里混用了 12、12+12、8+8+8、8+16 四种栅格，行尾留下的空列让
 * 右侧空出一大片，看起来像表单被截断了。
 *
 * 口径：宽屏 3 列（xl）、中屏 2 列（md）、窄屏 1 列（xs）。
 * 多行输入独占整行；成对出现的字段各占半行；需要容纳说明文字的字段占两格。
 * 这样每一行在 xl 视口下都正好铺满 24 栅格 —— 既不留空列，也不留断层。
 */
import type { ColProps } from "antd";

/** 单值字段：宽屏 1/3 格、中屏 1/2、窄屏整行 */
export const FIELD_COL: ColProps = { xs: 24, md: 12, xl: 8 };

/** 成对字段：宽屏各占半行，使该行铺满 24 栅格（不留第三格空位） */
export const HALF_COL: ColProps = { xs: 24, md: 12, xl: 12 };

/** 宽字段：占两格，用于标签或 extra 说明文字较长的项（如存储驱动） */
export const WIDE_COL: ColProps = { xs: 24, md: 24, xl: 16 };

/** 整行元素：多行文本等需要完整宽度、不该被切成一格的字段 */
export const FULL_COL: ColProps = { xs: 24, md: 24, xl: 24 };

/** 行间距：水平 16 与既有写法一致；垂直 0（Form.Item 自带底部间距） */
export const ROW_GUTTER: [number, number] = [16, 0];
