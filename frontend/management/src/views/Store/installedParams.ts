/** 已安装应用「安装参数」变量解析（卡片弹窗与测试共用）：
 *  安装记录里的 vars 快照与 .env 内容都是 KEY=VALUE 行文本，这里统一拆成
 *  键值行——注释行与空行跳过，值去掉包裹引号后原样返回。 */

/** 变量条目 */
export interface InstalledParam {
  /** 变量名 */
  key: string;
  /** 变量取值（已去引号） */
  value: string;
}

/** 去掉值两侧成对的引号（与后端 dotenv 写入口径对应） */
function unquote(value: string): string {
  if (value.length < 2) {
    return value;
  }
  const first = value[0];
  const last = value[value.length - 1];
  if (first !== last || (first !== '"' && first !== "'")) {
    return value;
  }
  return value.slice(1, -1);
}

/** 解析 KEY=VALUE 文本为变量条目（去重、保序） */
export function parseEnvPairs(text: string): InstalledParam[] {
  const out: InstalledParam[] = [];
  const seen = new Set<string>();
  for (const raw of text.replace(/\r\n/g, "\n").split("\n")) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) {
      continue;
    }
    const body = line.startsWith("export ") ? line.slice(7) : line;
    const idx = body.indexOf("=");
    const key = (idx < 0 ? body : body.slice(0, idx)).trim();
    if (!key || seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push({
      key,
      value: idx < 0 ? "" : unquote(body.slice(idx + 1).trim()),
    });
  }
  return out;
}
