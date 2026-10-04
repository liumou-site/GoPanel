// sections.go 资产分区定义：分区表、引用关系与幂等键。
package assetpack

import (
	"cnb.cool/liumou.site/GoPanel/internal/model/assetpack"
	bastion "cnb.cool/liumou.site/GoPanel/internal/model/bastion"
	certificate "cnb.cool/liumou.site/GoPanel/internal/model/certificate"
	database "cnb.cool/liumou.site/GoPanel/internal/model/database"
	dnsaccount "cnb.cool/liumou.site/GoPanel/internal/model/dnsaccount"
	proxy "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	upstream "cnb.cool/liumou.site/GoPanel/internal/model/upstream"
)

// refSpec 描述一个引用字段（Go 字段名 → 目标分区键）。
type refSpec struct {
	field  string // 引用字段的 Go 字段名
	target string // 被引用资产的分区键
}

// section 描述一个资产分区。
type section struct {
	key  string             // 分区键（表名）
	seed func() interface{} // 构造 *[]*T
	refs []refSpec
	// 幂等键：idCols 为冲突列名，idFields 为对应 Go 字段名（用于拼键）
	idCols   []string
	idFields []string
}

// 普通资产表以 uuid 为幂等键。
var uuidIdentity = struct {
	cols   []string
	fields []string
}{
	cols:   []string{`uuid`},
	fields: []string{`Uuid`},
}

// sections 按被依赖在前的顺序排列（保证导入时先建被引用资产）。
func sections() []section {
	return []section{
		{key: assetpack.SectionDNSAccount, seed: func() interface{} { return &[]*dnsaccount.Account{} }, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionCertificate, seed: func() interface{} { return &[]*certificate.Certificate{} }, refs: []refSpec{
			{`DNSAccountUuid`, assetpack.SectionDNSAccount},
		}, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionUpstreamNode, seed: func() interface{} { return &[]*upstream.Node{} }, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionUpstream, seed: func() interface{} { return &[]*upstream.Upstream{} }, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionUpstreamNodeBind, seed: func() interface{} { return &[]*upstream.NodeBind{} }, refs: []refSpec{
			{`NodeUuid`, assetpack.SectionUpstreamNode},
			{`UpstreamUuid`, assetpack.SectionUpstream},
		}, idCols: []string{`upstream_uuid`, `node_uuid`}, idFields: []string{`UpstreamUuid`, `NodeUuid`}},
		{key: assetpack.SectionReverseProxy, seed: func() interface{} { return &[]*proxy.ReverseProxy{} }, refs: []refSpec{
			{`SslCertUuid`, assetpack.SectionCertificate},
			{`ParentUuid`, assetpack.SectionReverseProxy},
		}, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionProxyBind, seed: func() interface{} { return &[]*proxy.UpstreamBind{} }, refs: []refSpec{
			{`ProxyUuid`, assetpack.SectionReverseProxy},
			{`UpstreamUuid`, assetpack.SectionUpstream},
		}, idCols: []string{`proxy_uuid`, `upstream_uuid`}, idFields: []string{`ProxyUuid`, `UpstreamUuid`}},
		{key: assetpack.SectionHostGroup, seed: func() interface{} { return &[]*bastion.HostGroup{} }, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionHost, seed: func() interface{} { return &[]*bastion.Host{} }, refs: []refSpec{
			{`GroupUuid`, assetpack.SectionHostGroup},
		}, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionDatabase, seed: func() interface{} { return &[]*database.Database{} }, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionDatabaseUser, seed: func() interface{} { return &[]*database.DatabaseUser{} }, refs: []refSpec{
			{`InstanceUuid`, assetpack.SectionDatabase},
		}, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionDatabaseGrant, seed: func() interface{} { return &[]*database.DatabaseGrant{} }, refs: []refSpec{
			{`InstanceUuid`, assetpack.SectionDatabase},
			{`UserUuid`, assetpack.SectionDatabaseUser},
		}, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionDatabaseMysql, seed: func() interface{} { return &[]*database.DatabaseMysql{} }, refs: []refSpec{
			{`InstanceUuid`, assetpack.SectionDatabase},
			{`UserUuid`, assetpack.SectionDatabaseUser},
		}, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionDatabasePg, seed: func() interface{} { return &[]*database.DatabasePostgresql{} }, refs: []refSpec{
			{`InstanceUuid`, assetpack.SectionDatabase},
			{`UserUuid`, assetpack.SectionDatabaseUser},
		}, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
		{key: assetpack.SectionDatabaseMongo, seed: func() interface{} { return &[]*database.DatabaseMongodb{} }, refs: []refSpec{
			{`InstanceUuid`, assetpack.SectionDatabase},
			{`UserUuid`, assetpack.SectionDatabaseUser},
		}, idCols: uuidIdentity.cols, idFields: uuidIdentity.fields},
	}
}
