package webfingerprint

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

//go:embed vocab.json
var vocabFS embed.FS

// LangDef 语言词表项。
type LangDef struct {
	ID     string   `json:"id"`
	NameCN string   `json:"nameCn"`
	NameEN string   `json:"nameEn"`
	// Implies 语言隐含的候选服务器（2026-10-24，如 php → apache/nginx/iis）。
	// 候选关系而非确定推导：识别出 PHP 只说明服务器"可能是 nginx、绝不可能 tomcat"。
	// 引擎据此把候选服务器补进画像（implied、非 Confirmed），POC 过滤与链路视图消费。
	Implies []string `json:"implies,omitempty"`
}

// TechDef 技术栈词表项。
// Category：app（框架/CMS/OA/产品）、server（Web 服务器/容器）、lang（语言，词表内单列）、
// 以及 2026-10-23 扩容的 os / waf / cdn / device。
// 语言单独放在 Langs 里，避免把 “nginx” 误当成应用框架参与不匹配判断。
type TechDef struct {
	ID       string   `json:"id"`
	Category string   `json:"category"`
	Implies  []string `json:"implies"`
	NameCN   string   `json:"nameCn"`
	NameEN   string   `json:"nameEn,omitempty"`
	Aliases  []string `json:"aliases,omitempty"`
	Cats     []string `json:"cats,omitempty"`    // 展示用分类（合并库补充）
	Website  string   `json:"website,omitempty"` // 官网（合并库补充）
	Origin   []string `json:"origin,omitempty"`  // 出处（builtin + 各合并来源）
}

// ValidTechCategories 允许的技术类别。
var ValidTechCategories = map[string]bool{
	"app": true, "server": true,
	"os": true, "waf": true, "cdn": true, "device": true,
}

type vocabFile struct {
	Version int       `json:"version"`
	Langs   []LangDef `json:"langs"`
	Techs   []TechDef `json:"techs"`
}

// Vocab 词表查询器（只读，加载后并发安全）。
type Vocab struct {
	Version int
	Langs   []LangDef
	Techs   []TechDef

	byID       map[string]*TechDef
	byAlias    map[string]string
	langSet    map[string]bool
	langByID   map[string]*LangDef // 语言 id → 定义（ImpliesClosure 从语言展开用，2026-10-24）
	children   map[string][]string // 父技术 -> 子技术（implies 反向边，用于“插件/子框架”关联判断）
}

var (
	defaultVocabOnce sync.Once
	defaultVocab     *Vocab
	defaultVocabErr  error
)

// DefaultVocab 返回内置词表（单例）。
func DefaultVocab() (*Vocab, error) {
	defaultVocabOnce.Do(func() {
		raw, err := vocabFS.ReadFile("vocab.json")
		if err != nil {
			defaultVocabErr = fmt.Errorf("webfingerprint: 读取 vocab.json 失败: %w", err)
			return
		}
		v, err := LoadVocabFromBytes(raw)
		if err != nil {
			defaultVocabErr = err
			return
		}
		defaultVocab = v
	})
	return defaultVocab, defaultVocabErr
}

// LoadVocabFromBytes 从 JSON 字节构建词表（控制器下发/节点缓存文件共用）。
func LoadVocabFromBytes(raw []byte) (*Vocab, error) {
	var vf vocabFile
	if err := json.Unmarshal(raw, &vf); err != nil {
		return nil, fmt.Errorf("webfingerprint: 解析 vocab.json 失败: %w", err)
	}
	return newVocab(vf)
}

// MustVocab 测试/内置场景使用；解析失败直接 panic（词表是编译期资源）。
func MustVocab() *Vocab {
	v, err := DefaultVocab()
	if err != nil {
		panic(err)
	}
	return v
}

// DefaultVocabRaw 内置词表 JSON 原文（控制器种子导入用）。
func DefaultVocabRaw() ([]byte, error) { return vocabFS.ReadFile("vocab.json") }

func newVocab(vf vocabFile) (*Vocab, error) {
	v := &Vocab{
		Version:  vf.Version,
		Langs:    vf.Langs,
		Techs:    vf.Techs,
		byID:     make(map[string]*TechDef, len(vf.Techs)),
		byAlias:  make(map[string]string, len(vf.Techs)*2),
		langSet:  make(map[string]bool, len(vf.Langs)),
		langByID: make(map[string]*LangDef, len(vf.Langs)),
		children: make(map[string][]string, len(vf.Techs)),
	}
	for i := range vf.Langs {
		l := &vf.Langs[i]
		l.ID = strings.ToLower(strings.TrimSpace(l.ID))
		if l.ID == "" {
			return nil, fmt.Errorf("webfingerprint: 语言词表存在空 ID")
		}
		if v.langSet[l.ID] {
			return nil, fmt.Errorf("webfingerprint: 语言词表 ID 重复: %s", l.ID)
		}
		v.langSet[l.ID] = true
		v.langByID[l.ID] = l
	}
	for i := range vf.Techs {
		def := &v.Techs[i]
		def.ID = strings.ToLower(strings.TrimSpace(def.ID))
		def.Category = strings.ToLower(strings.TrimSpace(def.Category))
		if def.ID == "" {
			return nil, fmt.Errorf("webfingerprint: 技术词表存在空 ID")
		}
		if _, ok := v.byID[def.ID]; ok {
			return nil, fmt.Errorf("webfingerprint: 技术词表 ID 重复: %s", def.ID)
		}
		if !ValidTechCategories[def.Category] {
			return nil, fmt.Errorf("webfingerprint: 技术 %s 的 category=%q 非法（只允许 app/server/os/waf/cdn/device）", def.ID, def.Category)
		}
		v.byID[def.ID] = def
	}
	// 别名必须在全部 ID 注册后建立，避免“别名与另一个 ID 冲突”被静默覆盖。
	for i := range v.Techs {
		def := &v.Techs[i]
		names := append([]string{def.ID}, def.Aliases...)
		for _, a := range names {
			alias := strings.ToLower(strings.TrimSpace(a))
			if alias == "" {
				continue
			}
			if existing, ok := v.byAlias[alias]; ok && existing != def.ID {
				return nil, fmt.Errorf("webfingerprint: 词表别名冲突: %q 同时属于 %s 与 %s", alias, existing, def.ID)
			}
			v.byAlias[alias] = def.ID
		}
	}
	// 校验 implies 指向存在的语言或技术，并检测自引用；同时建立反向父子表。
	for _, def := range v.Techs {
		for _, imp := range def.Implies {
			key := strings.ToLower(strings.TrimSpace(imp))
			if key == "" {
				continue
			}
			if key == def.ID {
				return nil, fmt.Errorf("webfingerprint: 技术 %s 的 implies 自引用", def.ID)
			}
			if _, ok := v.langSet[key]; ok {
				continue
			}
			if _, ok := v.byID[key]; ok {
				v.children[key] = append(v.children[key], def.ID)
				continue
			}
			return nil, fmt.Errorf("webfingerprint: 技术 %s 的 implies=%q 未在词表中定义", def.ID, imp)
		}
	}
	// 语言的 implies（候选服务器，2026-10-24）同样校验目标存在性与自引用；
	// 不进 children 反向表（“java 的子技术”语义留给技术间父子关系，不掺语言候选）。
	for _, l := range v.Langs {
		for _, imp := range l.Implies {
			key := strings.ToLower(strings.TrimSpace(imp))
			if key == "" {
				continue
			}
			if key == l.ID {
				return nil, fmt.Errorf("webfingerprint: 语言 %s 的 implies 自引用", l.ID)
			}
			if _, ok := v.langSet[key]; ok {
				continue
			}
			if _, ok := v.byID[key]; ok {
				continue
			}
			return nil, fmt.Errorf("webfingerprint: 语言 %s 的 implies=%q 未在词表中定义", l.ID, imp)
		}
	}
	return v, nil
}

// NormalizeTech 把别名/大小写归一到规范 ID；未知 ID 原样返回小写。
func (v *Vocab) NormalizeTech(id string) string {
	s := strings.ToLower(strings.TrimSpace(id))
	if s == "" {
		return ""
	}
	if s == "all" {
		return "all"
	}
	if canonical, ok := v.byAlias[s]; ok {
		return canonical
	}
	return s
}

// LookupTech 查询规范技术定义。
func (v *Vocab) LookupTech(id string) (TechDef, bool) {
	id = v.NormalizeTech(id)
	def, ok := v.byID[id]
	if !ok || def == nil {
		return TechDef{}, false
	}
	return *def, true
}

// CategoryOf 返回技术类别；未知技术返回 unclassified（不参与类别不匹配跳过）。
func (v *Vocab) CategoryOf(id string) string {
	def, ok := v.LookupTech(id)
	if !ok {
		return "unclassified"
	}
	return def.Category
}

// IsLang 是否为词表中的语言。
func (v *Vocab) IsLang(id string) bool {
	return v.langSet[strings.ToLower(strings.TrimSpace(id))]
}

// IsTech 是否为词表中的技术。
func (v *Vocab) IsTech(id string) bool {
	_, ok := v.LookupTech(id)
	return ok
}

// ImpliesClosure 返回输入集合及其全部 implies 后继（含语言），保持稳定顺序。
func (v *Vocab) ImpliesClosure(ids []string) []string {
	order, _ := v.ImpliesClosureDetail(ids)
	return order
}

// ImpliesClosureDetail 同 ImpliesClosure，额外返回"候选节点集"（candidates）——
// 经语言→服务器候选边（LangDef.Implies，如 php→apache）进入闭包的节点。
// 候选边语义是"可能承载"而非"必然存在"：置信度不能沿它传播（画像确认）、
// 也不能穿过它把候选服务器承载的其它语言连进语言闭包（php→iis→asp/aspx 污染），
// 因此候选节点在 BFS 中是叶子（不再展开）。seen 集合天然防环（java↔tomcat 安全）。
func (v *Vocab) ImpliesClosureDetail(ids []string) ([]string, map[string]bool) {
	type node struct {
		id  string
		sep bool // sep=true：经语言候选边进入的叶子，不展开
	}
	seen := make(map[string]bool, len(ids)*2)
	out := make([]string, 0, len(ids)*2)
	candidates := make(map[string]bool)
	queue := make([]node, 0, len(ids))
	for _, id := range ids {
		key := strings.ToLower(strings.TrimSpace(id))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
		queue = append(queue, node{id: key})
	}
	impliedOf := func(cur string) ([]string, bool) { // 后继 + 是否语言候选边
		if lang, ok := v.langByID[cur]; ok {
			return lang.Implies, true
		}
		if def, ok := v.byID[cur]; ok {
			return def.Implies, false
		}
		return nil, false
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.sep {
			continue
		}
		imps, fromLang := impliedOf(cur.id)
		for _, imp := range imps {
			key := strings.ToLower(strings.TrimSpace(imp))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, key)
			if fromLang {
				candidates[key] = true
			}
			queue = append(queue, node{id: key, sep: fromLang})
		}
	}
	return out, candidates
}

// ImpliedLangs 返回输入技术集合隐含的语言（不含 all）。
func (v *Vocab) ImpliedLangs(ids []string) []string {
	closure := v.ImpliesClosure(ids)
	out := make([]string, 0, len(closure))
	for _, id := range closure {
		if id == "all" {
			continue
		}
		if v.langSet[id] {
			out = append(out, id)
		}
	}
	return out
}

// RelatedTech 判断 POC 想要的技术是否与站点已确认技术存在父子关联。
//
// 典型场景：站点只识别出 WordPress，POC 针对 WooCommerce/Elementor 插件——
// 插件是否安装未知，不能因为“应用框架已确认且不含 woocommerce”就跳过，否则会漏扫。
// 反向也成立：站点确认 Spring Boot（隐含 Spring），POC 只写 Spring 时 profile 已补齐，走精确命中。
func (v *Vocab) RelatedTech(want []string, confirmed map[string]bool) bool {
	if len(want) == 0 || len(confirmed) == 0 {
		return false
	}
	for c := range confirmed {
		for _, w := range want {
			if w == c {
				return true
			}
			if v.isDescendant(w, c) || v.isDescendant(c, w) {
				return true
			}
		}
	}
	return false
}

func (v *Vocab) isDescendant(child, ancestor string) bool {
	child = strings.ToLower(strings.TrimSpace(child))
	ancestor = strings.ToLower(strings.TrimSpace(ancestor))
	if child == "" || ancestor == "" || child == ancestor {
		return child == ancestor
	}
	seen := map[string]bool{ancestor: true}
	queue := []string{ancestor}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, c := range v.children[cur] {
			if c == child {
				return true
			}
			if !seen[c] {
				seen[c] = true
				queue = append(queue, c)
			}
		}
	}
	return false
}

// TechIDs 返回全部技术规范 ID（GUI 建议清单/单测用）。
func (v *Vocab) TechIDs() []string {
	out := make([]string, 0, len(v.byID))
	for id := range v.byID {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// TechByCategory 返回 POC Tech 标签中属于指定类别的规范 ID。
func (v *Vocab) TechByCategory(ids []string, category string) []string {
	category = strings.ToLower(strings.TrimSpace(category))
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		canonical := v.NormalizeTech(id)
		if canonical == "" || canonical == "all" || seen[canonical] {
			continue
		}
		if v.CategoryOf(canonical) != category {
			continue
		}
		seen[canonical] = true
		out = append(out, canonical)
	}
	return out
}

// DeclaredLangs 返回 POC 声明的语言 ∪ Tech 隐含语言（已去重、去 all）。
func (v *Vocab) DeclaredLangs(t Tags) []string {
	if t.LangAll() {
		return nil
	}
	ids := make([]string, 0, len(t.Lang)+len(t.Tech))
	ids = append(ids, t.Lang...)
	ids = append(ids, t.Tech...)
	closure := v.ImpliesClosure(ids)
	out := make([]string, 0, len(closure))
	seen := make(map[string]bool, len(closure))
	for _, id := range closure {
		if id == "all" || !v.langSet[id] || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
