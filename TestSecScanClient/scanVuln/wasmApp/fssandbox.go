package wasmApp

// ============================================================
// 插件目录沙箱「中央注册表」（节点侧镜像）
//
// 权威在控制器（dispatch/PluginFsSandbox.go）：管理员在 GUI「插件商店 > 设置 > 插件目录
// 沙箱」登记条目并开关权限 → 控制器落盘 → 下发给各扫描节点。本文件是节点上的**副本**，
// 保证节点离线/重启后仍按上次授权放行。
//
// 与「插件包内 fsaccess.json 声明」的关系（两套并存，判定顺序固定）：
//   ① 中央注册表非空时**优先**按它判定（用户口径：所有插件访问外部路径都必须在此注册）；
//   ② 注册表为空（控制器尚未下发过）时退回插件包内声明 —— 保证既有插件不因升级而失效。
//
// 权限维度：读 / 写 / 创建 / 执行。其中"创建"是独立于"写"的开关：
//   - 目标已存在 → 需要 write；
//   - 目标不存在（新建文件或目录）→ 需要 create。
// 这样管理员可以只放行"改已有文件"而不放行"凭空新建"。
// ============================================================

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// FsSandboxFileName 节点侧注册表文件（ScanConfig 下）
const FsSandboxFileName = "pluginFsSandbox.json"

// FsSandboxPerm 一条条目的四个权限位（与控制器的 FsPerm 同名同义）
type FsSandboxPerm struct {
	Read   bool `json:"read"`
	Write  bool `json:"write"`
	Create bool `json:"create"`
	Exec   bool `json:"exec"`
}

// FsSandboxEntry 注册表条目（与控制器的 FsSandboxEntry 同构）
//
// 路径是**单字段** + Platforms 标签：同一需求在不同平台路径不同时登记多条。
type FsSandboxEntry struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`      // file | dir
	Path      string   `json:"path"`      // 路径（已归一）
	Platforms []string `json:"platforms"` // 适用平台；空=全部平台
	// Host 登记来源端（gui/controller/scan/aiagent，空=未标注）。
	// ★ 2026-10-13 补字段：控制器自 2026-10-12 起就带 Host 下发，而本结构体没这个字段
	// ⇒ json.Unmarshal 静默丢弃 ⇒ 本端**无法按来源端过滤**，GUI 登记的条目会被当成
	// "节点也获准访问"（跨端越权）。能力门禁必须靠它区分"这条是给谁批的"。
	Host       string        `json:"host"`
	Perm       FsSandboxPerm `json:"perm"` // 管理员授予的权限位
	Source     string        `json:"source"`
	Plugin     string        `json:"plugin"`
	PluginName string        `json:"pluginName"`
	// Needs 插件声明的所需权限（界面置灰用）；本端不参与判定，仅随包透传（2026-10-13）
	Needs []string `json:"needs"`
}

// FsSandboxConfig 注册表总配置
type FsSandboxConfig struct {
	Master  FsSandboxPerm    `json:"master"`
	Entries []FsSandboxEntry `json:"entries"`
}

// fsSandboxState 进程内缓存（宿主放行判定读它，避免每次读盘）
var fsSandboxState struct {
	mu     sync.RWMutex
	cfg    FsSandboxConfig
	loaded bool
}

// ApplyFsSandboxConfig 接收控制器下发的注册表：整体覆盖 + 落盘。
// 整体覆盖是刻意的：管理员删掉的条目必须同时在节点上消失，否则"取消授权"永远不生效。
func ApplyFsSandboxConfig(cfg FsSandboxConfig) {
	fsSandboxState.mu.Lock()
	fsSandboxState.cfg = cfg
	fsSandboxState.loaded = true
	snapshot := cfg
	fsSandboxState.mu.Unlock()
	fsSandboxPersist(snapshot)
	fsAudit("插件目录沙箱注册表已更新：条目 %d（读 %v / 写 %v / 创建 %v / 执行 %v 为默认策略）",
		len(cfg.Entries), cfg.Master.Read, cfg.Master.Write, cfg.Master.Create, cfg.Master.Exec)
}

// ApplyFsSandboxConfigJSON 从下发的 JSON 载荷应用注册表（兼容整帧与内层 Data 两种形态）。
//
// ★ 判别"整帧"不能靠"反序列化是否报错（2026-10-13）"：整帧 `{CommandA, Data:{...}}`
// 反序列化到 FsSandboxConfig **不会报错**（未知名段被忽略 ⇒ 得到一份空配置），
// 于是"退一层再试"的兜底分支永远进不去 —— 现场表现成"下发成功、注册表却空了"，
// 也就是**整份授权静默失效**（且日志显示更新 0 条，看着还挺正常）。
// 必须显式看有没有 Data 段。调用方（scanFun/TCPData.go）目前已自行取过内层，
// 这层兜底是防"以后有人直接调本函数"踩坑。
func ApplyFsSandboxConfigJSON(raw []byte) error {
	var probe struct {
		Data json.RawMessage `json:"Data"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return err
	}
	body := raw
	if len(probe.Data) > 0 {
		body = probe.Data
	}
	var cfg FsSandboxConfig
	if err := json.Unmarshal(body, &cfg); err != nil {
		return err
	}
	ApplyFsSandboxConfig(cfg)
	return nil
}

// ApplyFsSandboxConfigJSON 管理器入口（供 scanFun/TCPData.go 的下发分支调用）
func (m *PluginManager) ApplyFsSandboxConfigJSON(raw []byte) error {
	return ApplyFsSandboxConfigJSON(raw)
}

// CurrentFsSandbox 当前注册表快照
func CurrentFsSandbox() FsSandboxConfig {
	fsSandboxState.mu.RLock()
	defer fsSandboxState.mu.RUnlock()
	return fsSandboxState.cfg
}

// fsSandboxHasEntries 注册表是否非空（空表 = 控制器尚未下发，退回插件包内声明）
func fsSandboxHasEntries() bool {
	fsSandboxState.mu.RLock()
	defer fsSandboxState.mu.RUnlock()
	return fsSandboxState.loaded && len(fsSandboxState.cfg.Entries) > 0
}

// fsSandboxPersist 落盘（ScanConfig/pluginFsSandbox.json）
func fsSandboxPersist(cfg FsSandboxConfig) {
	p := nodeFsSandboxPath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	data, _ := json.MarshalIndent(cfg, "", "  ")
	_ = os.WriteFile(p, data, 0o644)
}

// LoadFsSandboxFromDisk 启动时从磁盘恢复（控制器下发前的空窗期用上次的表）
func LoadFsSandboxFromDisk() {
	p := nodeFsSandboxPath()
	if p == "" {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var cfg FsSandboxConfig
	if json.Unmarshal(data, &cfg) != nil {
		return
	}
	fsSandboxState.mu.Lock()
	fsSandboxState.cfg = cfg
	fsSandboxState.loaded = true
	fsSandboxState.mu.Unlock()
}

// nodeFsSandboxPath 注册表文件路径（与 pluginFsGrant.json 同级）
func nodeFsSandboxPath() string {
	dir := confGetDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "ScanConfig", FsSandboxFileName)
}

// ============================================================
// 判定
// ============================================================

// fsOpLabel 操作名的展示文案（审计与报错都用它，避免日志里出现 read/write 中英混排）
func fsOpLabel(op string) string {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "read":
		return "读"
	case "write":
		return "写"
	case "create":
		return "创建"
	case "exec":
		return "执行"
	}
	return op
}

// fsSandboxPermAllows 权限位是否允许该操作
func fsSandboxPermAllows(perm FsSandboxPerm, op string) bool {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "read":
		return perm.Read
	case "write":
		return perm.Write
	case "create":
		return perm.Create
	case "exec":
		return perm.Exec
	}
	return false
}

// fsSandboxModeOf 把四个权限位压成 fsaccess 那套 mode 串（read/write/readwrite），
// 供既有授权表（FsGrant）与审计日志复用同一口径。
func fsSandboxModeOf(perm FsSandboxPerm) string {
	switch {
	case perm.Read && perm.Write:
		return "readwrite"
	case perm.Write:
		return "write"
	case perm.Read:
		return "read"
	}
	return ""
}

// fsSandboxResolvePath 取条目在当前平台下的路径；本平台不适用则返回 ok=false。
func fsSandboxResolvePath(e FsSandboxEntry, goos string) (string, bool) {
	if strings.TrimSpace(e.Path) == "" {
		return "", false
	}
	if !fsSandboxPlatformsApply(e.Platforms, goos) {
		return "", false
	}
	p, _ := fsSandboxNormalizePath(e.Path)
	if p == "" {
		return "", false
	}
	return p, true
}

// fsSandboxPlatformsApply 条目是否适用于该平台（空平台表 = 全部平台适用）
func fsSandboxPlatformsApply(plats []string, goos string) bool {
	if len(plats) == 0 {
		return true
	}
	g := strings.ToLower(strings.TrimSpace(goos))
	for _, p := range plats {
		if strings.EqualFold(strings.TrimSpace(p), g) {
			return true
		}
	}
	return false
}

// fsSandboxNormalizePath 路径归一（**与控制器的同名字段算法必须一致**）。
//
// Windows 同一路径有四种写法（C:\a / C:\\a / C:/a / //srv/share），全部归一成 `C:/a`
// 形态，否则"插件请求 C:\a\b"匹配不上"管理员登记的 C:/a/b"。
func fsSandboxNormalizePath(p string) (string, []string) {
	s := strings.TrimSpace(p)
	if s == "" {
		return "", nil
	}
	hadBackslash := strings.Contains(s, `\`)
	s = strings.ReplaceAll(s, `\`, "/")
	unc := strings.HasPrefix(s, "//")
	var b strings.Builder
	prevSlash := false
	for _, r := range s {
		if r == '/' {
			if prevSlash {
				continue
			}
			prevSlash = true
			b.WriteRune('/')
			continue
		}
		prevSlash = false
		b.WriteRune(r)
	}
	s = b.String()
	if s == "" {
		return "", nil
	}
	clean := strings.TrimSuffix(s, "/")
	if clean == "" {
		clean = "/"
	}
	if unc {
		clean = "//" + strings.TrimLeft(strings.TrimSuffix(strings.TrimPrefix(s, "//"), "/"), "/")
	}
	return clean, fsSandboxInferPlatforms(clean, hadBackslash)
}

// fsSandboxInferPlatforms 由路径形态推断适用平台（nil = 全平台）
func fsSandboxInferPlatforms(clean string, hadBackslash bool) []string {
	low := strings.ToLower(clean)
	if len(low) >= 2 && low[1] == ':' && low[0] >= 'a' && low[0] <= 'z' {
		return []string{"windows"}
	}
	if strings.HasPrefix(low, "//") {
		return []string{"windows"}
	}
	if hadBackslash {
		return []string{"windows"}
	}
	if strings.HasPrefix(clean, "/") {
		return []string{"linux", "darwin"}
	}
	return nil
}

// matchFsSandboxEntry 把插件请求的路径匹配到注册表中的一条已授权条目。
// 返回：目标路径 target、授权子树根 root、是否命中。
//
// 只有**命中且权限位允许**才算命中；命中但权限不够时返回 ok=false 且 reason 非空，
// 以便调用方给出"已登记但未开启该权限"这种更准确的报错（而不是笼统的"未注册"）。
func matchFsSandboxEntry(raw, op, goos string) (target, root string, ok bool, reason string) {
	// 请求路径用与登记路径**同一套**归一算法：Windows 下插件可能传 `C:\a\b`、
	// 管理员登记的却是 `C:/a/b`，两边不归一就永远匹配不上。
	req, _ := fsSandboxNormalizePath(raw)
	if req == "" {
		return "", "", false, ""
	}
	cfg := CurrentFsSandbox()
	for i := range cfg.Entries {
		e := cfg.Entries[i]
		resolved, has := fsSandboxResolvePath(e, goos)
		if !has {
			continue // 该条目未登记当前平台 ⇒ 在本平台不适用
		}
		hit := false
		if strings.EqualFold(strings.TrimSpace(e.Kind), "file") {
			// 声明为文件：只放行它自己（整棵子树不放）
			hit = fsPathEqual(resolved, req)
			root = normalizeSlashes(resolved + "/..")
		} else {
			hit = fsPathEqual(resolved, req) || fsPathUnder(resolved, req)
			root = resolved
		}
		if !hit {
			continue
		}
		target = req
		if !fsSandboxPermAllows(e.Perm, op) {
			return "", "", false, "条目「" + e.ID + "」已登记但未开启「" + fsOpLabel(op) + "」权限"
		}
		return target, root, true, ""
	}
	return "", "", false, ""
}

// fsSandboxAllows 中央注册表是否放行该请求（供宿主判定入口调用）
func fsSandboxAllows(raw, op, goos string) (target, root string, ok bool, reason string) {
	return matchFsSandboxEntry(raw, op, goos)
}

// fsSandboxNeedCreate 写入目标尚不存在时，是否还额外需要「创建」权限。
// 独立于 write：管理员可以只放行改写已有文件，不放行凭空新建。
func fsSandboxNeedCreate(target string) bool {
	if target == "" {
		return true
	}
	_, err := os.Stat(filepath.FromSlash(target))
	return err != nil
}

// ReportFsAccessDeclarations 插件包自带 fsaccess.json 时，由宿主**代为登记**到中央注册表。
//
// 为什么不只靠插件自己调用 app_register_fs_entry：
//   - 插件可能在初始化钩子里忘调用 / 调用前就崩了 —— 声明文件是静态的，一定能读到；
//   - 声明文件能被商店上架审核、也能被人肉核对，比翻 wasm 代码找调用点可靠；
//   - 节点比 GUI 先启动时条目照样进表（控制器落盘），GUI 后打开也能看到。
//
// 幂等：id 由 plugin+name+path 派生，每次启动重复登记都落在同一条记录上。
// 登记不自带权限（控制器按总开关初始化），管理员仍需逐条开启。
//
// ★ 上报失败必须留痕（2026-10-12 三修）：此前 SendTcpDataJson 的返回值被丢弃、且无论发送
// 成败都无条件写一条"已登记"的审计 —— 现场表现成"节点明明报了、控制器表里就是没有，
// 两边都没有任何错误信息"。现在发送失败单独记日志、且**不再谎报**审计。
//
// 注意：本函数**不声明 needs**（控制器侧的"所需权限"）。fsaccess.json 的 mode 只有
// read/write/readwrite，没有 create/exec —— 若拿它去填 needs，控制器会把 create/exec
// 判成"插件不需要"而在界面上置灰，等于**凭空给节点侧加了一条无法表达的限制**。
// 故节点登记条目的四项权限保持全部可点，直到声明文件具备完整权限词汇表为止。
func ReportFsAccessDeclarations(p *Plugin) {
	if p == nil || p.FsAccess == nil || len(p.FsAccess.Entries) == 0 {
		return
	}
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	for _, e := range p.FsAccess.Entries {
		pathVal := strings.TrimSpace(e.Path)
		if pathVal == "" {
			continue // 纯逻辑键条目（system.hosts 等）由宿主直接解析，不必登记成路径
		}
		name := strings.TrimSpace(e.ID)
		if name == "" {
			name = pathVal
		}
		err := conf.Call.SendTcpDataJson(nil, "scan", "RegisterPluginFsEntry", "", "",
			"RegisterPluginFsEntry", map[string]any{
				"plugin":     p.UUID,
				"pluginName": p.Name,
				"name":       name,
				"kind":       "dir",
				"path":       pathVal,
				"platforms":  e.Platforms,
				"reason":     e.Reason,
			})
		if err != nil {
			pluginLogf("插件[%s] 沙箱条目登记上报失败（path=%s）：%v", p.UUID, pathVal, err)
			continue
		}
		fsAudit("插件 %s 按声明文件登记沙箱条目：%s", p.UUID, pathVal)
	}
}

// fsSandboxStamp 审计时间戳（统一格式，便于按时间排查放行记录）
func fsSandboxStamp() string { return time.Now().Format("2006-01-02 15:04:05") }

// fsSandboxNameFromPath 由路径末段兜底一个展示名（与控制器同名函数同一口径）。
// 只取末段会撞名（/etc/hosts 与 C:/Windows/.../hosts 都叫 hosts），故末段很短时带父目录。
func fsSandboxNameFromPath(cleanPath string) string {
	if cleanPath == "" {
		return ""
	}
	segs := strings.Split(strings.Trim(cleanPath, "/"), "/")
	last := segs[len(segs)-1]
	if last == "" {
		return cleanPath
	}
	if len(segs) >= 2 && len(last) <= 12 {
		return segs[len(segs)-2] + "/" + last
	}
	return last
}

// fsSandboxDeriveID 由 来源端 + 插件 uuid + 名称 + 路径派生稳定 id（与控制器同一算法）。
//
// ★ 必须逐字一致（2026-10-12 三修）：控制器侧 2026-10-12 起把**登记来源端**也并进 id
// （`id = host+plugin+name+path`，否则同一插件在 gui/scan 两端的同名路径会互相顶掉），
// 而本函数当时没跟着改 ⇒ 两端对同一个条目派生出**不同 id**：宿主函数回给插件的 id
// 与控制器注册表里的 id 对不上（插件拿它去查授权/对账必然落空）。
// 节点的来源端恒为 "scan"（与控制器 fsSandboxHostFromChannel("scan") 的推导结果一致）。
//
// 幂等：插件每次启动重复注册同一路径仍得到同一 id ⇒ 不会堆积。
func fsSandboxDeriveID(pluginUUID, name, pathVal, host string) string {
	p := strings.TrimSpace(pluginUUID)
	n := strings.TrimSpace(name)
	q := strings.TrimSpace(pathVal)
	h := strings.TrimSpace(host)
	parts := make([]string, 0, 4)
	if h != "" {
		parts = append(parts, fsSandboxSlug(h))
	}
	if p != "" {
		parts = append(parts, fsSandboxSlug(p))
	}
	if n != "" {
		parts = append(parts, fsSandboxSlug(n))
	}
	if q != "" {
		parts = append(parts, fsSandboxSlug(q))
	}
	if len(parts) == 0 {
		return ""
	}
	if p == "" {
		parts = append([]string{"manual"}, parts...)
	}
	return strings.Join(parts, "-")
}

// ============================================================
// 能力门禁（2026-10-13，与控制器 fsSandboxCapabilityGate 同一口径）
//
// 背景：Hosts/DNS 这类能力由宿主原生代码替插件读写**本机**系统文件，此前完全不看注册表
// ⇒ 权限位一个没开、插件照样能读出 hosts（用户实测报障）。
// 现在按「来源端 + 插件 + 路径 + 权限位」判定，语义与自动登记一致：登记 ≠ 放行。
// ============================================================

// FsCapabilityGate 判定一次「宿主能力访问本机文件」是否放行。
//
// 返回空串 = 放行；非空 = 拒绝原因（调用方原样回给插件，插件侧可见）。
// 未登记时**自动登记**（走控制器，权限位按总开关初始化）并拒绝本次访问 ——
// 管理员在 GUI 上能看到这条申请，逐条开启后才会放行。
//
// host 恒为 "scan"（本端身份）；path 由调用方给**本机解析后的真实路径**
// （如 linuxMacWin.HostsPath()），这样跨平台路径差异不会影响匹配。
func FsCapabilityGate(plugin, pluginName, path, action string) string {
	plugin = strings.TrimSpace(plugin)
	if plugin == "" {
		return "请求未携带插件标识，无法按注册表放行"
	}
	op := "read"
	if strings.EqualFold(strings.TrimSpace(action), "set") {
		op = "write"
	}
	want, _ := fsSandboxNormalizePath(path)
	if want == "" {
		return "目标路径为空"
	}
	cfg := CurrentFsSandbox()
	matchedID := ""
	for _, e := range cfg.Entries {
		if !strings.EqualFold(strings.TrimSpace(e.Plugin), plugin) {
			continue
		}
		// ★ 必须按来源端过滤：GUI 登记的条目不是给本节点批的（2026-10-13 补 Host 字段）
		if e.Host != "scan" {
			continue
		}
		// 能力门禁同时接受 file 与 capability（capability 的 path 就是能力键，如 system.dns）
		ek := strings.ToLower(strings.TrimSpace(e.Kind))
		if ek != "file" && ek != "capability" {
			continue
		}
		if !fsSandboxPlatformsApply(e.Platforms, fsRuntimeGOOS) {
			continue
		}
		got, _ := fsSandboxNormalizePath(e.Path)
		if got != want {
			continue
		}
		if matchedID == "" {
			matchedID = e.ID
		}
		if fsSandboxPermAllows(e.Perm, op) {
			return ""
		}
	}
	if matchedID != "" {
		fsAudit("插件 %s 能力访问被拒（已登记但未开启「%s」）：%s", plugin, fsOpLabel(op), path)
		return "条目「" + matchedID + "」已登记但未开启「" + fsOpLabel(op) + "」权限（请在「插件商店 > 设置 > 插件目录沙箱」scan 端开启）"
	}
	// 未登记：自动登记（登记 ≠ 放行）+ 拒绝
	if err := reportFsCapabilityEntry(plugin, pluginName, want); err != nil {
		fsAudit("插件 %s 能力访问未登记，自动登记上报失败：%v", plugin, err)
		return "插件尚未登记该访问，且自动登记上报失败：" + err.Error()
	}
	fsAudit("插件 %s 能力访问未登记：已自动登记 %s，本次拒绝", plugin, want)
	return "插件尚未登记该访问：已自动登记「" + want + "」，请在「插件商店 > 设置 > 插件目录沙箱」开启对应权限后重试"
}

// reportFsCapabilityEntry 把一条能力访问自动登记到控制器（与 fsaccess.json 代报同一通道）。
// 由控制器派生条目 id 与权限位（本端不自行授权，登记只是"申请"）。
func reportFsCapabilityEntry(plugin, pluginName, path string) error {
	if conf.Call.SendTcpDataJson == nil {
		return fmt.Errorf("发送通道不可用")
	}
	name := fsSandboxNameFromPath(path)
	return conf.Call.SendTcpDataJson(nil, "scan", "RegisterPluginFsEntry", "", "",
		"RegisterPluginFsEntry", map[string]any{
			"plugin":     plugin,
			"pluginName": pluginName,
			"name":       name,
			"kind":       "file",
			"path":       path,
			// needs 由本端声明读/写：能力访问只涉及这两维（create/exec 与 hosts 无关）
			"needs":  []string{"read", "write"},
			"reason": "插件通过宿主能力访问本机系统文件（运行时自动登记）",
		})
}

// fsSandboxSlug 把任意字符串压成 [a-z0-9-] 形态
func fsSandboxSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.' || r == '/' || r == '\\' || r == ':':
			if b.Len() > 0 && b.String()[b.Len()-1] != '-' {
				b.WriteRune('-')
			}
		}
	}
	return strings.Trim(b.String(), "-")
}
