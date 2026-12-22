/** 编排变量提取与配置行同步：从 compose YAML 的 ${VAR:-default} 等插值提取变量名与默认值 */

export interface ComposeVariable {
  /** 变量名 */
  name: string;
  /** 编排文件中声明的默认值（无默认值为空串） */
  defaultValue: string;
  /** 必填变量（${VAR:?err} / ${VAR?err}） */
  required: boolean;
}

export interface ComposeVarRow extends ComposeVariable {
  /** 当前配置值（初始为默认值） */
  value: string;
  /** true=从编排内容自动提取（变量名固定），false=手动添加 */
  extracted: boolean;
}

const VAR_NAME_RE = /^[A-Za-z_][A-Za-z0-9_]*/;

/** 去掉默认值两端的成对引号 */
function unquote(raw: string): string {
  const trimmed = raw.trim();
  if (trimmed.length >= 2) {
    const first = trimmed[0];
    const last = trimmed[trimmed.length - 1];
    if (first === last && (first === '"' || first === "'")) {
      return trimmed.slice(1, -1);
    }
  }
  return trimmed;
}

function addVariable(
  target: Map<string, ComposeVariable>,
  next: ComposeVariable,
) {
  const existing = target.get(next.name);
  if (!existing) {
    target.set(next.name, next);
    return;
  }
  if (existing.defaultValue === "" && next.defaultValue !== "") {
    existing.defaultValue = next.defaultValue;
  }
  if (next.required) existing.required = true;
}

/** 解析 ${VAR} / ${VAR:-default} / ${VAR:?err} 等花括号表达式 */
function parseBraced(expr: string, target: Map<string, ComposeVariable>) {
  const match =
    /^([A-Za-z_][A-Za-z0-9_]*)(?:(:-|-|:\?|\?|:\+|\+)([\s\S]*))?$/.exec(expr);
  if (!match) return;
  const name = match[1];
  const op = match[2] ?? "";
  const rest = match[3] ?? "";
  let defaultValue = "";
  let required = false;
  if (op === ":-" || op === "-") {
    defaultValue = unquote(rest);
  } else if (op === ":?" || op === "?") {
    required = true;
  }
  addVariable(target, { name, defaultValue, required });
  // 默认值中可能嵌套 ${OTHER:-x}，递归提取
  if (rest.includes("$")) {
    for (const nested of extractComposeVariables(rest)) {
      addVariable(target, nested);
    }
  }
}

/**
 * 从 compose 内容提取变量名与默认值。
 * 支持 ${VAR}、${VAR:-default}、${VAR-default}、${VAR:?err}、${VAR?err}、
 * ${VAR:+alt}、${VAR+alt} 与 $VAR；$$ 视为转义跳过。
 * 同名变量只保留首次出现，默认值合并首个非空声明。
 */
export function extractComposeVariables(content: string): ComposeVariable[] {
  const found = new Map<string, ComposeVariable>();
  let i = 0;
  while (i < content.length) {
    const ch = content[i];
    if (ch !== "$") {
      i += 1;
      continue;
    }
    const next = content[i + 1];
    if (next === "$") {
      i += 2;
      continue;
    }
    if (next === "{") {
      let depth = 1;
      let j = i + 2;
      while (j < content.length && depth > 0) {
        if (content[j] === "$" && content[j + 1] === "{") {
          depth += 1;
          j += 2;
          continue;
        }
        if (content[j] === "}") depth -= 1;
        j += 1;
      }
      if (depth === 0) {
        parseBraced(content.slice(i + 2, j - 1), found);
        i = j;
        continue;
      }
      i += 1;
      continue;
    }
    const match = VAR_NAME_RE.exec(content.slice(i + 1));
    if (match) {
      addVariable(found, {
        name: match[0],
        defaultValue: "",
        required: false,
      });
      i += 1 + match[0].length;
      continue;
    }
    i += 1;
  }
  return [...found.values()];
}

/** 把提取结果转为可编辑行（值初始为默认值） */
export function rowsFromExtracted(
  extracted: ComposeVariable[],
): ComposeVarRow[] {
  return extracted.map((v) => ({
    ...v,
    value: v.defaultValue,
    extracted: true,
  }));
}

/**
 * 编排内容变化时同步变量行：保留用户已改的值与手动新增行，
 * 新增/移除自动提取变量；内容未导致变化时返回原数组避免无谓渲染。
 */
export function syncComposeVarRows(
  prev: ComposeVarRow[],
  content: string,
): ComposeVarRow[] {
  const extracted = extractComposeVariables(content);
  const prevByName = new Map(
    prev.filter((r) => r.extracted).map((r) => [r.name, r]),
  );
  const next: ComposeVarRow[] = extracted.map((v) => {
    const old = prevByName.get(v.name);
    if (!old) return { ...v, value: v.defaultValue, extracted: true };
    const untouched = old.value === old.defaultValue;
    return {
      ...old,
      defaultValue: v.defaultValue,
      value: untouched ? v.defaultValue : old.value,
      required: v.required,
    };
  });
  const extractedNames = new Set(extracted.map((v) => v.name));
  for (const row of prev) {
    if (row.extracted) continue;
    if (extractedNames.has(row.name.trim())) continue;
    next.push(row);
  }
  return JSON.stringify(prev) === JSON.stringify(next) ? prev : next;
}

/** 提交前校验并生成变量表（空变量名的手动行忽略） */
export function buildComposeVariables(rows: ComposeVarRow[]): {
  variables: Record<string, string>;
  error?: string;
} {
  const variables: Record<string, string> = {};
  const seen = new Set<string>();
  for (const row of rows) {
    const name = row.name.trim();
    if (!name) {
      if (row.extracted) return { variables: {}, error: "存在空的变量名" };
      continue;
    }
    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(name)) {
      return { variables: {}, error: `变量名不合法：${name}` };
    }
    if (seen.has(name)) {
      return { variables: {}, error: `变量名重复：${name}` };
    }
    seen.add(name);
    variables[name] = row.value;
  }
  return { variables };
}
