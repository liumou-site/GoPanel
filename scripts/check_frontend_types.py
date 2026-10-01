#!/usr/bin/env python3
"""前端类型定义与后端结构体一致性检查。

用法:
    python3 scripts/check_frontend_types.py

依据:
    - 后端结构体源码（backend/、application/）中的 json 标签
    - 前端类型定义 frontend/management/src/api/**/*.ts

检查规则:
    每个前端接口的响应类型字段集合，必须与后端返回结构体的 json 字段集合
    完全一致——字段名大小写敏感，且不允许增加或减少字段。

说明:
    MAPPING 中登记的是「前端类型名 -> 后端结构体（文件#类型名）」的人工确认映射；
    HAND_WRITTEN 登记由 handler 内联 map / 匿名结构体返回的字段集。
    未登记的类型属于以下范围，不在本检查内：
      - webcore 框架自带接口（PascalCase 信封，如 /index、/task/*、/manager/user 等）；
      - 第三方库返回类型（如 ip2region 的 IpInfo）；
      - 前端内部使用的请求参数 / UI 辅助类型。
    新增本公司自研接口时，请同步在 MAPPING 或 HAND_WRITTEN 中登记。
"""
import glob
import os
import re
import sys

# 前端类型 -> 后端结构体（文件#类型名）
MAPPING = {
    # 后端结构体直接序列化返回
    'AboutInfo': 'backend/service/upgrade/types.go#AboutInfo',
    'BastionCheckResult': 'backend/service/bastion/types.go#CheckResult',
    'BastionHost': 'backend/service/bastion/types.go#HostView',
    'BastionSecurityState': 'backend/service/bastion/types.go#GateState',
    'BastionStatus': 'backend/service/bastion/types.go#StatusView',
    'CertificateItem': 'backend/service/ssl/service.go#View',
    'CertificateStatusInfo': 'backend/service/ssl/service.go#StatusView',
    'DNSAccountItem': 'backend/service/dnsaccount/service.go#View',
    'DockerContainerItem': 'backend/service/docker_service.go#DockerContainerItem',
    'DockerImageItem': 'backend/service/docker_infra.go#DockerImageItem',
    'DockerNetworkItem': 'backend/service/docker_infra.go#DockerNetworkItem',
    'DockerSystemInfo': 'backend/service/docker_infra.go#DockerSystemInfo',
    'DockerVolumeItem': 'backend/service/docker_infra.go#DockerVolumeItem',
    'FirewallRule': 'backend/service/firewall/types.go#Rule',
    'FirewallStatus': 'backend/service/firewall/types.go#Status',
    'HostEnvironment': 'backend/service/sysinfo/types.go#Environment',
    'HostMetrics': 'backend/service/sysinfo/types.go#Metrics',
    'HostOverview': 'backend/service/sysinfo/types.go#Overview',
    'LoginBgInfo': 'backend/pkg/loginbg/loginbg.go#Options',
    'PortFirewallStatus': 'backend/service/firewall/types.go#PortStatus',
    'PortListResult': 'backend/service/port_service.go#PortListResult',
    'PortOverview': 'backend/service/sysinfo/types.go#PortOverview',
    'PortProcess': 'backend/service/sysinfo/types.go#PortProcess',
    'PortRecord': 'backend/service/sysinfo/types.go#Port',
    'PortStats': 'backend/service/sysinfo/types.go#PortStats',
    'RenewSettingsInfo': 'backend/service/ssl/renew_settings.go#RenewSettingsView',
    'SSHRootLogin': 'backend/service/sshmanager/root_login.go#RootLoginInfo',
    'SSHWhitelist': 'backend/service/sshmanager/types.go#Whitelist',
    'SafeEntryGuide': 'application/handler/safe_entry_guide.go#guidePage',
    'SafeEntryInfo': 'backend/service/safe_entry.go#SafeEntryInfo',
    'StoreApplyResult': 'internal/service/store/store_app_service.go#StoreApplyResult',
    'StoreAppItem': 'internal/service/store/store_app_service.go#StoreAppView',
    'StoreInstalledDetail': 'internal/service/store/store_detail.go#StoreInstalledDetail',
    'StoreInstalledItem': 'internal/model/store/model.go#Installed',
    'StoreMount': 'internal/service/store/store_spec.go#StoreMount',
    # StoreOption 的 options 为子对象数组，字段名需要一一对应（见 check_store_option）
    'StoreOption': 'internal/service/store/store_spec.go#StoreOption',
    'StoreOverview': 'internal/service/store/store_app_service.go#StoreOverview',
    'StorePlanResult': 'internal/service/store/store_install.go#StoreInstallPlan',
    'StorePort': 'internal/service/store/store_spec.go#StorePort',
    'StoreRepoItem': 'internal/model/store/model.go#Repo',
    'UpgradeInfo': 'backend/service/upgrade/types.go#UpgradeInfo',
    'UpgradeProgress': 'backend/service/upgrade/types.go#Progress',
    'UpstreamNodeItem': 'backend/model/upstream.go#UpstreamNode',
}

# 前端类型 -> 后端内联返回的字段集合（handler 中的 map/匿名结构体）
HAND_WRITTEN = {
    # handler 内联 map / 匿名结构体返回（后端字段集）
    'AuthEntryInfo': ['installed', 'setupPath', 'dbConnected', 'dbType', 'dbDatabase',
                      'enabled', 'entryPath', 'loginPath'],
    'BastionHostListResult': ['list', 'total', 'page', 'size'],
    'CertificateListResult': ['list', 'total', 'page', 'size'],
    'ConfigImportResult': ['message', 'backupPath'],
    'CorsResult': ['effective', 'defaults', 'source'],
    'DNSAccountListResult': ['list', 'total', 'page', 'size'],
    'DNSConfigInfo': ['base_url', 'configured', 'key_masked'],
    'DNSRecordListResult': ['list', 'total', 'page', 'size'],
    'DashboardData': ['cards', 'blocks', 'license', 'showExpirationTime', 'buildInfo'],
    'FirewallRuleListResult': ['list', 'total'],
    'FirewallStatusResult': ['status', 'environment'],
    'HostIpInfo': ['clientIP', 'lanIP', 'wanIP', 'wanQueryTime'],
    'HostNodeListResult': ['list', 'total', 'page', 'size'],
    'IpWhitelistListResult': ['list', 'total'],
    'LoginBgUploadResult': ['url', 'savePath', 'size'],
    'OpsMessage': ['message'],
    'PortDetailResult': ['port', 'rules'],
    'ProxyDetailResult': ['proxy', 'upstreams'],
    'ProxyListResult': ['list', 'total', 'page', 'size'],
    'ReplaceUrlResult': ['total'],
    'SSHKeyListResult': ['list', 'total', 'user', 'path', 'environment'],
    'SSHLoginLogResult': ['list', 'total', 'page', 'size', 'files'],
    'SSHStatusResult': ['status', 'environment'],
    'StoreAppListResult': ['list', 'total', 'page', 'size'],
    'StoreInstalledListResult': ['list', 'total', 'page', 'size'],
    'StoreRepoListResult': ['list', 'total', 'page', 'size'],
    'UpgradeProgressResult': ['progress', 'has_pending', 'pending_path'],
    'UpstreamListResult': ['list', 'total', 'page', 'size'],
}

TS_API_ROOT = 'frontend/management/src'
# 前端类型定义分布目录（api 与 types 下都有）
REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def resolve_go_file(path):
    """解析结构体所在文件：登记路径在目录搬迁后可能已失效，按候选顺序回退查找"""
    if os.path.exists(path):
        return path
    parts = path.split('/')
    candidates = []
    if parts[0] in ('backend', 'application'):
        candidates.append(os.path.join('internal', *parts[1:]))
        candidates.append(os.path.join('internal', 'handler', *parts[1:]))
        if len(parts) > 2 and parts[1] == 'service':
            candidates.append(os.path.join('internal', 'handler', *parts[2:]))
    for cand in candidates:
        if os.path.exists(cand):
            return cand
    # 末级兜底：按「相对路径后缀」在候选根目录下搜索同名文件
    suffix = '/'.join(parts[1:]) if len(parts) > 1 else path
    for base in ('internal', 'backend', 'application'):
        if not os.path.isdir(base):
            continue
        for f in glob.glob(os.path.join(base, '**', '*.go'), recursive=True):
            if f.replace(os.sep, '/').endswith(suffix):
                return f
    # 末级兜底：在结构体所在域目录下找同名文件，找不到则退到「目录关键字」匹配
    stem = os.path.basename(suffix)
    domain = parts[2] if len(parts) > 2 else ''
    files = glob.glob(os.path.join('internal', '**', '*.go'), recursive=True)
    if domain:
        same_stem = [f for f in files if os.path.basename(f) == stem]
        exact = [f for f in same_stem if os.sep + domain + os.sep in f]
        if exact:
            return exact[0]
        # 目录/文件名都已改名：退化为「域关键字出现在路径中」的同类文件
        token = domain.replace('_', '').lower()
        near = [f for f in files
                if token and token in f.replace(os.sep, '/').replace('_', '').lower()
                and not f.endswith('_test.go')]
        return near[0] if near else path
    return path


def candidate_go_files(path):
    """按登记路径给出候选 Go 文件（目录搬迁后登记路径可能已失效）"""
    resolved = resolve_go_file(path)
    files = [resolved]
    parts = path.split('/')
    token = (parts[2].replace('_', '').lower() if len(parts) > 2 else '')
    if token:
        for f in glob.glob(os.path.join('internal', '**', '*.go'), recursive=True):
            flat = f.replace(os.sep, '/').replace('_', '').lower()
            if token in flat and not f.endswith('_test.go') and f not in files:
                files.append(f)
    return files


def parse_go_struct(path, name, root=None):
    """解析 Go 结构体的 json 字段集合（展开匿名嵌入字段）"""
    if root is None:
        root = REPO_ROOT
    for file in candidate_go_files(path):
        try:
            src = open(file, encoding='utf-8').read()
        except OSError:
            continue
        if not re.search(r'^type ' + re.escape(name) + r' struct \{', src, re.M):
            continue
        fields = parse_go_struct_source(src, name, root=root, seen=set())
        if fields:
            return fields
    return {}


def _find_struct_file(root, name):
    """在 root 目录下定位声明 name 结构体的文件"""
    for f in glob.glob(os.path.join(root, '**', '*.go'), recursive=True):
        if f.endswith('_test.go'):
            continue
        src = open(f, encoding='utf-8').read()
        if re.search(r'^type ' + re.escape(name) + r' struct \{', src, re.M):
            return f, src
    return None, None


def parse_go_struct_source(src, name, root=None, seen=None):
    """解析结构体字段；匿名嵌入结构体会递归展开（root 为仓库搜索根目录）"""
    if seen is None:
        seen = set()
    if name in seen:
        return {}
    seen.add(name)
    m = re.search(r'^type ' + re.escape(name) + r' struct \{', src, re.M)
    if not m:
        return {}
    i = m.end()
    depth = 1
    while i < len(src) and depth > 0:
        if src[i] == '{':
            depth += 1
        elif src[i] == '}':
            depth -= 1
        i += 1
    body = src[m.end():i - 1]
    fields = {}
    for line in body.split('\n'):
        line = line.split('//')[0].strip()
        fm = re.match(r'^([A-Za-z_][\w]*)\s+(\[?\]?\*?[\w\.\[\]\*]+)(\s+`[^`]*`)?$', line)
        if not fm:
            # 匿名嵌入字段（如 `*model.StoreApp`）只有类型名
            embed = re.match(r'^(\*?[\w\.\[\]]+)$', line)
            if not embed:
                continue
            embed_type = embed.group(1).lstrip('*').split('.')[-1]
            fields.update(expand_embedded(embed_type, root, seen, src))
            continue
        ftype, fname, tag = fm.group(1), fm.group(2), fm.group(3) or ''
        if fname in ('json', 'gorm', 'xml', 'db') or ftype in ('json', 'gorm', 'xml', 'db'):
            continue
        # 匿名嵌入字段：展开其字段
        embed_type = ftype.lstrip('*').split('.')[-1]
        if fname == embed_type:
            embedded = expand_embedded(embed_type, root, seen, src)
            fields.update(embedded)
            continue
        jm = re.search(r'json:"([^"]*)"', tag)
        if jm:
            jn = jm.group(1).split(',')[0]
            if jn == '-':
                continue
            if not jn:
                jn = fname
        else:
            jn = fname
        fields[jn] = ftype
    return fields


def expand_embedded(name, root, seen, current_src=''):
    """展开匿名嵌入的结构体字段（优先当前文件，其次全局搜索）"""
    if name in seen:
        return {}
    if re.search(r'^type ' + re.escape(name) + r' struct \{', current_src or '', re.M):
        return parse_go_struct_source(current_src, name, root=root, seen=seen)
    if root is None:
        return {}
    _, src = _find_struct_file(root, name)
    if not src:
        return {}
    return parse_go_struct_source(src, name, root=root, seen=seen)


def parse_ts_interfaces(root):
    """解析 TS interface 的顶层字段（忽略内联子对象的内部字段）"""
    out = {}
    for f in glob.glob(root + '/**/*.ts', recursive=True):
        src = open(f, encoding='utf-8').read()
        for m in re.finditer(r'(?:export\s+)?interface\s+(\w+)\s*\{', src):
            name, i, depth = m.group(1), m.end(), 1
            while i < len(src) and depth > 0:
                if src[i] == '{':
                    depth += 1
                elif src[i] == '}':
                    depth -= 1
                i += 1
            body = src[m.end():i - 1]
            fields = []
            depth = 0
            for line in body.split('\n'):
                stripped = line.split('//')[0].strip()
                # 先处理收尾括号，再记录顶层字段
                opens = line.count('{') + line.count('<')
                closes = line.count('}') + line.count('>')
                if depth == 0:
                    fm = re.match(r'^(\w+)(\??):', stripped)
                    if fm:
                        fields.append(fm.group(1))
                depth += opens - closes
                if depth < 0:
                    depth = 0
            out.setdefault(name, (fields, f))
    return out


def main():
    ts = parse_ts_interfaces(TS_API_ROOT)
    report = []
    total = 0
    for ts_name, go_ref in sorted(MAPPING.items()):
        total += 1
        if ts_name not in ts:
            report.append((ts_name, '前端类型已不存在，请同步更新 MAPPING'))
            continue
        path, go_name = go_ref.split('#')
        go = parse_go_struct(path, go_name)
        if not go:
            report.append((ts_name, '后端结构体缺失: ' + go_ref))
            continue
        tsf, gf = set(ts[ts_name][0]), set(go.keys())
        if tsf != gf:
            report.append((ts_name, '前端缺少: %s / 前端多余: %s'
                           % (sorted(tsf - gf), sorted(gf - tsf))))
    for ts_name, go_fields in sorted(HAND_WRITTEN.items()):
        total += 1
        if ts_name not in ts:
            report.append((ts_name, '前端类型已不存在，请同步更新 HAND_WRITTEN'))
            continue
        tsf = set(ts[ts_name][0])
        if tsf != set(go_fields):
            report.append((ts_name, '前端缺少: %s / 前端多余: %s'
                           % (sorted(tsf - set(go_fields)), sorted(set(go_fields) - tsf))))
    for name, msg in report:
        print('MISMATCH %-34s %s' % (name, msg))
    print('检查完成：共 %d 项，%d 项不一致' % (total, len(report)))
    return 1 if report else 0


if __name__ == '__main__':
    sys.exit(main())
