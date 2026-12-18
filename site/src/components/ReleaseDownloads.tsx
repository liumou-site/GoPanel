import { Icon } from './Icons';
import { SITE } from '@/data/site';
import { formatBytes, formatReleaseDate, type LatestRelease, type ReleaseAsset, type ReleaseKind } from '@/utils/release';

interface ReleaseDownloadsProps {
  release: LatestRelease | null;
  loading: boolean;
}

const KIND_LABEL: Record<ReleaseKind, string> = {
  binary: 'Linux 二进制',
  checksums: '校验文件',
  other: '其他文件',
};

const KIND_ORDER: ReleaseKind[] = ['binary', 'checksums', 'other'];
const ARCH_ORDER = ['amd64', 'arm64', ''];

function sortAssets(assets: ReleaseAsset[]): ReleaseAsset[] {
  return [...assets].sort((a, b) => {
    const kindDiff = KIND_ORDER.indexOf(a.kind) - KIND_ORDER.indexOf(b.kind);
    if (kindDiff !== 0) return kindDiff;
    return ARCH_ORDER.indexOf(a.arch) - ARCH_ORDER.indexOf(b.arch);
  });
}

/** 「部署 → 直接下载」页签内容：展示从 CNB 实时读取到的最新版安装包直链 */
export function ReleaseDownloads({ release, loading }: ReleaseDownloadsProps) {
  if (loading) {
    return (
      <div className="release-state" role="status">
        <span className="release-spinner" aria-hidden="true" />
        <p>正在从 CNB 获取最新版本与下载链接…</p>
      </div>
    );
  }

  if (!release) {
    return (
      <div className="release-state">
        <p>暂时没能从 CNB 取到最新版本信息，可以直接前往 Releases 页面查看全部版本与安装包。</p>
        <a className="release-more" href={SITE.releases} target="_blank" rel="noopener noreferrer">
          打开 CNB Releases <Icon name="external" size={13} />
        </a>
      </div>
    );
  }

  const published = formatReleaseDate(release.publishedAt);
  const assets = sortAssets(release.assets);

  return (
    <div className="release">
      <div className="release-head">
        <div className="release-title">
          <span className="release-tag">{release.tag}</span>
          <span className="release-meta">
            最新正式版{published ? ` · ${published} 发布` : ''} · 实时取自 CNB Release
          </span>
        </div>
        <a className="release-more" href={release.releaseUrl} target="_blank" rel="noopener noreferrer">
          Release 说明 <Icon name="external" size={13} />
        </a>
      </div>

      {assets.length > 0 ? (
        <div className="release-grid">
          {assets.map((asset) => (
            <a
              key={asset.name}
              className={`release-item is-${asset.kind}`}
              href={asset.url}
              target="_blank"
              rel="noopener noreferrer"
              title={`下载 ${asset.name}`}
            >
              <span className="release-item-top">
                <span className="release-kind">
                  <i aria-hidden="true" />
                  {KIND_LABEL[asset.kind]}
                  {asset.arch ? ` · ${asset.arch}` : ''}
                </span>
                {asset.size > 0 && <span className="release-size">{formatBytes(asset.size)}</span>}
              </span>
              <span className="release-file mono">{asset.name}</span>
              <span className="release-dl" aria-hidden="true">
                <Icon name="arrow" size={15} />
              </span>
            </a>
          ))}
        </div>
      ) : (
        <p className="release-empty">这个 Release 暂未上传安装包，请前往 Releases 页面查看。</p>
      )}

      <p className="release-note">
        下载链接随 CNB 最新 Release 自动更新；一键脚本会自动选择对应架构的压缩包并校验 SHA256。
      </p>
    </div>
  );
}