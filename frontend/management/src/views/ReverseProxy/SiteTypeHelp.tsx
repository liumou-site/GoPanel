/** 网站类型帮助：解释为何不提供源码部署，并引导使用容器方式 */
export default function SiteTypeHelp() {
  return (
    <div style={{ maxWidth: 320, lineHeight: 1.7 }}>
      <div>
        <strong>为什么不提供源码部署？</strong>
      </div>
      <div>
        面板只负责接入已运行的服务，不内置源码构建、运行时安装、依赖管理和进程守护。
      </div>
      <div>
        推荐：先构建镜像，在「容器管理」创建容器并暴露端口，再回到这里绑定域名与上游；也可从「应用管理」选择模板。
      </div>
    </div>
  );
}
