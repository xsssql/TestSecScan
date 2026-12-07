package scanVuln

import (
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// S3 存储桶配置检测（vuln-000005）
// ============================================================
// S3 存储桶配置错误：Web 站点可能把目录映射到 AWS S3 / 阿里云 OSS / GCS 等对象存储桶，
// 若桶配置为公开列出（ListBucket 权限放开），访问目录 URL 会返回桶内文件列表，导致资源泄露。
//
// 检测方式（全局检测）：
//   1. 独立扫描：直接访问目标的基础路径（父目录，带/不带斜杠）检测 S3 列表；
//   2. 全局集成：目录浏览（vuln-000004）扫描的每个 URL 也会同时检查 S3 泄露；
//   3. 命中通过 reportS3Bucket 直接上报（不通过 onVulnFound，避免双重上报）。

// s3BucketScan 检测 S3 存储桶配置漏洞（vuln-000005）
func (s *Scanner) s3BucketScan() (int64, bool) {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}
	// 建立该域名404基线（排除误报）
	s.ensureNotFoundBaseline(baseReq)

	// 基础路径（父目录）：recursive 逐层生成
	bases := s.buildDirBasePaths("recursive", baseReq.URL)
	for _, base := range bases {
		if s.isClosed.Load() {
			break
		}
		// 同时访问带斜杠与不带斜杠（S3 桶根目录常见不带斜杠）
		for _, targetURL := range []string{base, strings.TrimSuffix(base, "/")} {
			if strings.TrimSpace(targetURL) == "" {
				continue
			}
			// S3 检查去重（2026-10-20，用户要求"vuln-000005 和 vuln-000004 一起检测时不要重复遍历目录"）：
			// 目录浏览（vuln-000004）的每一次探测都会顺带跑一遍 checkS3ForResponse，
			// 而 S3 判定只是"响应体 + 模板"的函数 ⇒ 已经判定过的（URL + 认证上下文）不必再发一次请求。
			// 注意：目录字典只访问"目录 + 字典项"、从不访问目录本身，所以裸目录 URL 仍会在这里被探测，覆盖面不丢。
			if S3CheckAlreadyDone(s.opt.TaskIde, "GET", targetURL, s.dirProbeHeaders(baseReq)) {
				continue
			}
			req := s.buildDirReq(baseReq, targetURL)
			resp, _ := s.sqliRequest(req)
			if resp == nil {
				continue
			}
			s.checkS3ForResponse(req, resp)
		}
	}
	// 上报走 reportS3Bucket，不通过 onVulnFound（避免双重上报）
	return s.privReqNum, false
}

// checkS3ForResponse 检查单个请求响应是否泄露 S3 存储桶资源（全局检测，vuln-000005）
// 命中后通过 reportS3Bucket 上报（自动去重，排除与404基线相似的页面）。
func (s *Scanner) checkS3ForResponse(req *T.HttpRequest, resp *T.HttpResponse) bool {
	if !s.opt.EnableS3Check || s.opt.S3VulnForm == nil || resp == nil {
		return false
	}
	// 排除与该域名404基线高度相似的响应（避免把404页当 S3 泄露）
	if s.isNotFoundBody(resp.Body) {
		return false
	}
	bodyText := s.respBodyText(resp) // 任务级页面编码：S3 列表特征按站点编码解码
	sig, hit := s3ListingSignature(bodyText)
	if !hit {
		return false
	}
	// 去重：同一 URL 只上报一次（本扫描器生命周期内）
	if s.reportedS3Buckets == nil {
		s.reportedS3Buckets = make(map[string]bool)
	}
	if s.reportedS3Buckets[req.URL] {
		return false
	}
	s.reportedS3Buckets[req.URL] = true

	// 上报 S3 存储桶泄露漏洞（vuln-000005）；命中特征词随结果上报（见 reportS3Bucket）
	s.reportS3Bucket(req, resp, sig, bodyText)
	return true
}

// reportS3Bucket 上报一条"S3 存储桶配置"漏洞（vuln-000005）到控制器。
//
// sig/matchedText 是命中的桶列表特征词与响应正文（2026-10-20 新增）：用户要求把这类"特权漏洞"的
// 检测关键字写进匹配结果 —— 否则结果里只有结论、没有依据，误报多的时候只能改扫描节点代码重新发布。
// 与 vuln-000006（应用错误）同款做法：直接给 detail 的 Sensitive* 三字段赋值（GUI 已支持渲染）。
func (s *Scanner) reportS3Bucket(req *T.HttpRequest, resp *T.HttpResponse, sig string, matchedText string) {
	vulnForm := s.opt.S3VulnForm
	if vulnForm == nil || s.opt.Flow == nil {
		return
	}

	// 用本次请求/响应构建单一证明快照
	snap := RequestResponseSnapshot{
		RequestMethod:  req.Method,
		RequestURL:     req.URL,
		RequestHeaders: req.Headers,
		RequestBody:    req.PostData,
		Cookie:         req.Cookie,
		Response:       resp,
		ReqAt:          time.Now().UnixMilli(),
	}
	detail := s.buildDetailForSnapshots(vulnForm, s.opt.Flow, []RequestResponseSnapshot{snap})
	if detail == nil {
		return
	}
	// 补充漏洞描述
	detail.IssueDescription = "检测到 S3/OSS 对象存储桶配置错误，目录可公开列出导致资源泄露。\n" + vulnForm.Description

	// 检测关键字写进匹配结果（2026-10-20，用户要求）：S3 的判定特征词只写在节点代码里时，
	// 结果里看不到"凭哪一条判定的"，误报调优必须改节点代码重新发布；这里随结果一起上报，
	// 复用敏感信息检测同款三字段（GUI「匹配结果」页直接展示并高亮）。
	if strings.TrimSpace(sig) != "" {
		detail.SensitiveKeywords = []string{sig}
		detail.SensitiveMatchRule = "S3/OSS 桶列表特征命中：" + sig
		detail.SensitiveText = sensitiveWindow(matchedText, []string{sig}, 200)
	}

	//2026-09-25：任务级 404 基线误报闸门——响应页与任务基线相似度超阈值 ⇒ 判定误报不上报
	if sim, hasBaseline, suppress := suppressByTaskBaselines(s.opt.TaskIde, s.baseHost, resp.Body); hasBaseline && suppress {
		//漏洞[%s]响应页与任务404基线相似度[%.2f]超过阈值[%.2f],判定误报不上报 URL[%s]
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.FpFilter-03"}, "",
			detail.VulnName, sim, fpBaselineSimilarity, req.URL)
		return
	}

	// 发送到控制器
	err := conf.Call.SendTcpDataJson(nil, "scan", "SaveScanVuln", "", "", "SaveScanVuln", detail)
	if err != nil {
		conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.s3Bucket-03"}, "",
			req.URL, err)
		return
	}
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.s3Bucket-02"}, "",
		req.URL)
}

// s3ListingStrongSignatures S3/OSS 桶列表的强特征（命中即判定）
var s3ListingStrongSignatures = []string{"listbucketresult", "<contents>", "<etag>", "x-amz-bucket-region"}

// s3ListingComboSignatures 组合特征（≥2 个命中判定）
var s3ListingComboSignatures = []string{"x-amz-request-id", "x-amz-id-2", "s3.amazonaws",
	"storage.googleapis", "<owner>", "<prefix>", "<key>", "<isdirectory>",
	"aliyuncs.com", "oss-cn-"}

// s3ListingSignature 判断响应是否为 S3/OSS 对象存储桶列表，并**返回命中的特征词**（2026-10-20）。
// 返回特征词是为了把"检测关键字"写进漏洞匹配结果（用户要求，见 reportS3Bucket）。
func s3ListingSignature(body string) (string, bool) {
	lower := strings.ToLower(body)
	for _, sig := range s3ListingStrongSignatures {
		if strings.Contains(lower, sig) {
			return sig, true
		}
	}
	hit := make([]string, 0, len(s3ListingComboSignatures))
	for _, sig := range s3ListingComboSignatures {
		if strings.Contains(lower, sig) {
			hit = append(hit, sig)
		}
	}
	if len(hit) >= 2 {
		return "combo:" + strings.Join(hit, "+"), true
	}
	return "", false
}
