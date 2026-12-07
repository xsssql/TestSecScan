package sca

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ============================================================================
// OSV 漏洞库客户端（2026-09-14）
// ============================================================================
// 流程：POST /v1/querybatch 批量按 (package, version) 查得漏洞 ID 列表（每批 ≤100 个组件），
// 再 GET /v1/vulns/{id} 拉详情（severity/CWE/修复版本）并按 ID 落盘缓存跨任务复用。
// 只报"该精确版本确实命中漏洞库"的结果——不做版本区间推断，避免误报。
// ============================================================================

const (
	// DefaultApiBase OSV 公共漏洞库（聚合 GHSA/CVE/OSV 等源）
	DefaultApiBase = "https://api.osv.dev"
	// queryBatchSize querybatch 单批组件数上限（OSV 限制 1000，取保守值）
	queryBatchSize = 100
	// vulnCacheTTL 漏洞详情缓存有效期（漏洞库条目会更新，过期重取）
	vulnCacheTTL = 7 * 24 * time.Hour
)

// Client OSV 查询客户端（可指定内网镜像 BaseURL，便于离线/内网部署）。
type Client struct {
	BaseURL string       // 空=DefaultApiBase
	HTTP    *http.Client // 空=默认 15s 直连
	Cache   string       // 详情缓存文件路径（空=不缓存）
	Now     func() time.Time

	mu        sync.Mutex
	cacheData *vulnCacheFile
}

type vulnCacheFile struct {
	Vulns map[string]vulnCacheEntry `json:"vulns"`
}

type vulnCacheEntry struct {
	At   int64           `json:"at"`
	Vuln json.RawMessage `json:"vuln"`
}

func (c *Client) baseURL() string {
	if strings.TrimSpace(c.BaseURL) == "" {
		return DefaultApiBase
	}
	return strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// ── querybatch：组件 → 漏洞 ID ──────────────────────────────────────────────

type osvQuery struct {
	Version string     `json:"version,omitempty"`
	Package osvPackage `json:"package"`
}

type osvBatchResp struct {
	Results []struct {
		Vulns []struct {
			ID string `json:"id"`
		} `json:"vulns"`
	} `json:"results"`
}

// QueryComponents 批量查询组件漏洞，返回与入参同序的漏洞 ID 列表（无漏洞为空切片）。
func (c *Client) QueryComponents(ctx context.Context, comps []Component) ([][]string, error) {
	out := make([][]string, len(comps))
	for start := 0; start < len(comps); start += queryBatchSize {
		end := start + queryBatchSize
		if end > len(comps) {
			end = len(comps)
		}
		batch := comps[start:end]
		queries := make([]osvQuery, 0, len(batch))
		for _, comp := range batch {
			queries = append(queries, osvQuery{
				Version: comp.Version,
				Package: osvPackage{Name: comp.Name, Ecosystem: comp.Ecosystem},
			})
		}
		body, err := json.Marshal(map[string]any{"queries": queries})
		if err != nil {
			return out, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL()+"/v1/querybatch", bytes.NewReader(body))
		if err != nil {
			return out, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.httpClient().Do(req)
		if err != nil {
			return out, err
		}
		raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if rerr != nil {
			return out, rerr
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return out, fmt.Errorf("querybatch HTTP %d: %s", resp.StatusCode, clipString(string(raw), 200))
		}
		var parsed osvBatchResp
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return out, fmt.Errorf("querybatch 响应解析失败: %w", err)
		}
		for i, r := range parsed.Results {
			idx := start + i
			if idx >= len(out) {
				break
			}
			ids := make([]string, 0, len(r.Vulns))
			for _, v := range r.Vulns {
				if v.ID != "" {
					ids = append(ids, v.ID)
				}
			}
			out[idx] = ids
		}
	}
	return out, nil
}

// ── 漏洞详情（带缓存）───────────────────────────────────────────────────────

// OSV schema 所需子集（具名类型便于按包精确匹配）
type osvPackage struct {
	Name      string `json:"name"`
	Ecosystem string `json:"ecosystem"`
}

type osvEvent struct {
	Introduced   string `json:"introduced,omitempty"`
	Fixed        string `json:"fixed,omitempty"`
	LastAffected string `json:"last_affected,omitempty"`
	Limit        string `json:"limit,omitempty"`
}

type osvRange struct {
	Type   string     `json:"type,omitempty"`
	Events []osvEvent `json:"events"`
}

type osvDatabaseSpecific struct {
	CweIds   []string `json:"cwe_ids"`
	Severity string   `json:"severity"`
}

type osvAffected struct {
	Package          osvPackage          `json:"package"`
	Versions         []string            `json:"versions,omitempty"`
	Ranges           []osvRange          `json:"ranges"`
	DatabaseSpecific osvDatabaseSpecific `json:"database_specific"`
}

type osvSeverity struct {
	Type  string `json:"type"`
	Score string `json:"score"`
}

type osvReference struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type osvVuln struct {
	ID               string              `json:"id"`
	Summary          string              `json:"summary"`
	Details          string              `json:"details"`
	Aliases          []string            `json:"aliases"`
	Severity         []osvSeverity       `json:"severity"`
	Affected         []osvAffected       `json:"affected"`
	DatabaseSpecific osvDatabaseSpecific `json:"database_specific"`
	References       []osvReference      `json:"references"`
}

// VulnDetail 拉取单个漏洞详情（命中缓存则直接用）。
// osvID 为空或响应异常时返回 ok=false（调用方跳过该条，不影响其它结果）。
func (c *Client) VulnDetail(ctx context.Context, osvID string) (*osvVuln, bool) {
	if strings.TrimSpace(osvID) == "" {
		return nil, false
	}
	if v, ok := c.cacheGet(osvID); ok {
		return v, true
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+"/v1/vulns/"+osvID, nil)
	if err != nil {
		return nil, false
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, false
	}
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if rerr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, false
	}
	var v osvVuln
	if err := json.Unmarshal(raw, &v); err != nil || v.ID == "" {
		return nil, false
	}
	c.cachePut(osvID, raw)
	return &v, true
}

// ── 缓存 ────────────────────────────────────────────────────────────────────

func (c *Client) loadCache() *vulnCacheFile {
	if c.cacheData != nil {
		return c.cacheData
	}
	cf := &vulnCacheFile{Vulns: map[string]vulnCacheEntry{}}
	if p := strings.TrimSpace(c.Cache); p != "" {
		if raw, err := os.ReadFile(p); err == nil {
			var loaded vulnCacheFile
			if json.Unmarshal(raw, &loaded) == nil && loaded.Vulns != nil {
				cf = &loaded
			}
		}
	}
	c.cacheData = cf
	return cf
}

func (c *Client) cacheGet(id string) (*osvVuln, bool) {
	c.mu.Lock()
	entry, ok := c.loadCache().Vulns[id]
	c.mu.Unlock()
	if !ok || c.now().Sub(time.Unix(entry.At, 0)) > vulnCacheTTL {
		return nil, false
	}
	var v osvVuln
	if json.Unmarshal(entry.Vuln, &v) != nil || v.ID == "" {
		return nil, false
	}
	return &v, true
}

func (c *Client) cachePut(id string, raw []byte) {
	if strings.TrimSpace(c.Cache) == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cf := c.loadCache()
	cf.Vulns[id] = vulnCacheEntry{At: c.now().Unix(), Vuln: json.RawMessage(append([]byte(nil), raw...))}
	data, err := json.Marshal(cf)
	if err != nil {
		return
	}
	if dir := filepath.Dir(c.Cache); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	_ = os.WriteFile(c.Cache, data, 0o644)
}

// ── 详情 → Finding ──────────────────────────────────────────────────────────

var cweRe = regexp.MustCompile(`^CWE-\d+$`)

// toFinding 把 OSV 详情映射为一条 Finding（组件取调用方传入的那个）。
func toFinding(comp Component, v *osvVuln) Finding {
	f := Finding{
		Component: comp,
		VulnId:    v.ID,
		Aliases:   append([]string(nil), v.Aliases...),
		Summary:   strings.TrimSpace(v.Summary),
		Details:   strings.TrimSpace(v.Details),
	}
	for _, a := range v.Aliases {
		if strings.HasPrefix(a, "CVE-") {
			f.CveId = a
			break
		}
	}
	// 严重度：优先 affected 内该包自己的评级（同一漏洞对不同包可不同），否则取顶层
	sev := Severity{Label: v.DatabaseSpecific.Severity}
	for _, s := range v.Severity {
		if score, err := strconv.ParseFloat(strings.TrimSpace(s.Score), 64); err == nil && score > 0 {
			sev.Cvss = score
			break
		}
	}
	for i := range v.Affected {
		af := &v.Affected[i]
		if !samePackage(af, comp) {
			continue
		}
		if af.DatabaseSpecific.Severity != "" {
			sev.Label = af.DatabaseSpecific.Severity
		}
		f.CweIds = normalizeCwe(af.DatabaseSpecific.CweIds)
		if f.Fixed == "" {
			f.Fixed = firstFixed(af.Ranges)
		}
		if mf := maxFixed(af.Ranges); mf != "" && (f.MaxFixed == "" || CompareVersions(mf, f.MaxFixed) > 0) {
			f.MaxFixed = mf
		}
		if ml := maxLastAffected(af.Ranges); ml != "" && (f.MaxLastAffected == "" || CompareVersions(ml, f.MaxLastAffected) > 0) {
			f.MaxLastAffected = ml
		}
	}
	if len(f.CweIds) == 0 {
		f.CweIds = normalizeCwe(v.DatabaseSpecific.CweIds)
	}
	f.Severity = sev
	for _, r := range v.References {
		if r.URL == "" {
			continue
		}
		f.Refs = append(f.Refs, r.URL)
		if len(f.Refs) >= 5 {
			break
		}
	}
	return f
}

// samePackage 判断 affected 条目是否就是我们查的那个包（生态为空视为匹配）。
func samePackage(af *osvAffected, comp Component) bool {
	return strings.EqualFold(af.Package.Name, comp.Name) &&
		(af.Package.Ecosystem == "" || strings.EqualFold(af.Package.Ecosystem, comp.Ecosystem))
}

// firstFixed 取该漏洞对某包的首个 fixed 版本（空=漏洞库未给出）。
func firstFixed(ranges []osvRange) string {
	for _, r := range ranges {
		for _, e := range r.Events {
			if e.Fixed != "" {
				return e.Fixed
			}
		}
	}
	return ""
}

// maxLastAffected 取该漏洞对某包全部 affected 区间里最高的 last_affected 版本。
// 漏洞库只给 last_affected、没给 fixed 时，推荐版本必须"高于它"。
func maxLastAffected(ranges []osvRange) string {
	best := ""
	for _, r := range ranges {
		for _, e := range r.Events {
			if e.LastAffected == "" {
				continue
			}
			if best == "" || CompareVersions(e.LastAffected, best) > 0 {
				best = e.LastAffected
			}
		}
	}
	return best
}

// maxFixed 取该漏洞对某包全部 affected 区间里最高的 fixed 版本。
// 组件级推荐版本必须覆盖所有 CVE 的修复版本，不能只看首个区间。
func maxFixed(ranges []osvRange) string {
	best := ""
	for _, r := range ranges {
		for _, e := range r.Events {
			if e.Fixed == "" {
				continue
			}
			if best == "" || CompareVersions(e.Fixed, best) > 0 {
				best = e.Fixed
			}
		}
	}
	return best
}

func normalizeCwe(in []string) []string {
	out := make([]string, 0, len(in))
	for _, c := range in {
		c = strings.ToUpper(strings.TrimSpace(c))
		if cweRe.MatchString(c) {
			out = append(out, c)
		}
	}
	return out
}

func clipString(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
