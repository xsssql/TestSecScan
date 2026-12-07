// Package wasmrt —— tree-sitter wasm 的 wazero 运行时封装（2026-09-14）
//
// 职责：加载内置的 tsaudit.wasm（tree-sitter 运行时 + 全语言语法，见 wasmassets），
// 通过 wazero（纯 Go WASM 运行时，无 CGo）调用其导出 ABI，把源码解析为扁平化 AST。
//
// 并发模型：shim 内部使用全局缓冲区（dump/字符串表），同一实例不可并发调用。
// 因此本包编译一次 wasm，按需实例化多个 module 组成**实例池**，Parse 借出/归还实例，
// 从而支持多文件并行解析且互不干扰。
package wasmrt

import (
	"context"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// Node 扁平化 AST 节点（由 wasm dump 解码）
type Node struct {
	Kind     string // tree-sitter 节点类型名，如 function_call_expression
	Field    string // 相对父节点的字段名，如 arguments / function / left（无则空）
	Parent   int32  // 父节点下标（根为 -1）
	Start    uint32 // 起始字节偏移
	End      uint32 // 结束字节偏移
	StartRow uint32
	StartCol uint32
	EndRow   uint32
	EndCol   uint32
	Named    bool
	Error    bool
	Missing  bool
}

// Tree 一次解析的结果
type Tree struct {
	Nodes    []Node
	Children [][]int32 // Children[i] = 节点 i 的子节点下标（按源码顺序）
	Root     int32
}

// NodeAt 按字节偏移取最内层节点（-1 表示无）（供把正则命中位置映射到 AST 节点）
func (t *Tree) NodeAt(off uint32) int32 {
	best := int32(-1)
	for i := range t.Nodes {
		n := &t.Nodes[i]
		if n.Start <= off && off < n.End {
			if best < 0 || (n.End-n.Start) < (t.Nodes[best].End-t.Nodes[best].Start) {
				best = int32(i)
			}
		}
	}
	return best
}

// Dump 以缩进文本输出子树（调试与构建语言 Profile 用）。
// src 用于截取节点对应的源码片段；maxDepth<=0 表示不限深度。
func (t *Tree) Dump(src []byte, maxDepth int) string {
	var b strings.Builder
	var walk func(idx int32, depth int)
	walk = func(idx int32, depth int) {
		if idx < 0 || int(idx) >= len(t.Nodes) {
			return
		}
		if maxDepth > 0 && depth > maxDepth {
			return
		}
		n := &t.Nodes[idx]
		b.WriteString(strings.Repeat("  ", depth))
		b.WriteString(n.Kind)
		if n.Field != "" {
			b.WriteString("#" + n.Field)
		}
		if n.Error {
			b.WriteString(" [ERROR]")
		}
		if n.Missing {
			b.WriteString(" [MISSING]")
		}
		if int(n.End) <= len(src) && n.End > n.Start {
			txt := strings.TrimSpace(string(src[n.Start:n.End]))
			if len(txt) > 46 {
				txt = txt[:46] + "…"
			}
			txt = strings.ReplaceAll(txt, "\n", "\\n")
			if txt != "" {
				b.WriteString("  ‹" + txt + "›")
			}
		}
		b.WriteString("\n")
		for _, c := range t.Children[idx] {
			walk(c, depth+1)
		}
	}
	walk(t.Root, 0)
	return b.String()
}

const (
	expAlloc    = "tsa_alloc"
	expFree     = "tsa_free"
	expLangCnt  = "tsa_lang_count"
	expLangName = "tsa_lang_name"
	expLangABI  = "tsa_lang_abi"
	expRtABI    = "tsa_runtime_abi"
	expParse    = "tsa_parse_dump"
)

// Runtime 编译后的 wasm 与实例池
type Runtime struct {
	ctx      context.Context
	rt       wazero.Runtime
	compiled wazero.CompiledModule

	langNames []string
	langIDs   map[string]int

	pool chan *instance
	mu   sync.Mutex
	live int // 已创建且未关闭的实例数
	max  int
}

type instance struct {
	ctx   context.Context
	mod   api.Module
	alloc api.Function
	free  api.Function
	parse api.Function
	mem   api.Memory
}

// New 编译 wasm 并预热一个实例；maxInstances 控制并行解析并发度（<=0 取 4）。
func New(ctx context.Context, wasmBytes []byte, maxInstances int) (*Runtime, error) {
	if len(wasmBytes) == 0 {
		return nil, fmt.Errorf("wasm 字节为空")
	}
	if maxInstances <= 0 {
		maxInstances = 4
	}
	rt := wazero.NewRuntime(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	compiled, err := rt.CompileModule(ctx, wasmBytes)
	if err != nil {
		_ = rt.Close(ctx)
		return nil, fmt.Errorf("编译 wasm 失败: %w", err)
	}
	r := &Runtime{ctx: ctx, rt: rt, compiled: compiled, langIDs: map[string]int{}, max: maxInstances,
		pool: make(chan *instance, maxInstances)}
	inst := r.acquire()
	if inst == nil {
		_ = rt.Close(ctx)
		return nil, fmt.Errorf("实例化 wasm 失败")
	}
	// 读取语言表（以 wasm 为唯一事实来源，避免 Go 侧硬编码漂移）
	n := int(callU32(inst, expLangCnt))
	for i := 0; i < n; i++ {
		name := readCStr(inst, uint32(callU32(inst, expLangName, uint64(i))))
		if name == "" {
			continue
		}
		r.langIDs[name] = i
		r.langNames = append(r.langNames, name)
	}
	r.pool <- inst
	return r, nil
}

// Close 释放运行时
func (r *Runtime) Close() error {
	// 清空池中实例由 Runtime.Close 统一回收
	return r.rt.Close(r.ctx)
}

// LangCount 语言数量
func (r *Runtime) LangCount() int { return len(r.langNames) }

// LangNames 全部语言名（顺序即 wasm 内 id 顺序）
func (r *Runtime) LangNames() []string { return append([]string(nil), r.langNames...) }

// LangID 语言名 → id
func (r *Runtime) LangID(name string) (int, bool) {
	id, ok := r.langIDs[name]
	return id, ok
}

// RuntimeABI 运行时 ABI 版本
func (r *Runtime) RuntimeABI() uint32 {
	inst := r.acquire()
	defer r.release(inst)
	return uint32(callU32(inst, expRtABI))
}

// LangABI 指定语言的语法 ABI 版本
func (r *Runtime) LangABI(id int) uint32 {
	inst := r.acquire()
	defer r.release(inst)
	return uint32(callU32(inst, expLangABI, uint64(id)))
}

func (r *Runtime) newInstance() (*instance, error) {
	name := fmt.Sprintf("tsaudit-%d", r.live)
	mod, err := r.rt.InstantiateModule(r.ctx, r.compiled,
		wazero.NewModuleConfig().WithName(name).WithStartFunctions())
	if err != nil {
		return nil, fmt.Errorf("实例化 wasm 失败: %w", err)
	}
	inst := &instance{ctx: r.ctx, mod: mod, mem: mod.Memory()}
	for _, f := range []struct {
		name string
		dst  *api.Function
	}{
		{expAlloc, &inst.alloc}, {expFree, &inst.free}, {expParse, &inst.parse},
	} {
		fn := mod.ExportedFunction(f.name)
		if fn == nil {
			return nil, fmt.Errorf("wasm 缺少导出函数 %s（资源版本不匹配？）", f.name)
		}
		*f.dst = fn
	}
	return inst, nil
}

// acquire 借出一个实例：优先复用池中空闲实例；池空且未达上限则新建；否则阻塞等待归还。
func (r *Runtime) acquire() *instance {
	select {
	case inst := <-r.pool:
		return inst
	default:
	}
	r.mu.Lock()
	if r.live < r.max {
		r.live++
		r.mu.Unlock()
		inst, err := r.newInstance()
		if err != nil {
			r.mu.Lock()
			r.live--
			r.mu.Unlock()
			return <-r.pool // 新建失败则退化为等待复用
		}
		return inst
	}
	r.mu.Unlock()
	return <-r.pool
}

func (r *Runtime) release(inst *instance) {
	if inst == nil {
		return
	}
	select {
	case r.pool <- inst:
	default:
		// 池满（并发下降）：关闭多余实例
		_ = inst.mod.Close(inst.ctx)
		r.mu.Lock()
		r.live--
		r.mu.Unlock()
	}
}

func callU32(inst *instance, name string, args ...uint64) uint64 {
	fn := inst.mod.ExportedFunction(name)
	if fn == nil {
		return 0
	}
	res, err := fn.Call(inst.ctx, args...)
	if err != nil || len(res) == 0 {
		return 0
	}
	return res[0]
}

func readCStr(inst *instance, ptr uint32) string {
	if ptr == 0 {
		return ""
	}
	var out []byte
	for i := uint32(0); i < 4096; i++ {
		b, ok := inst.mem.Read(ptr+i, 1)
		if !ok || len(b) == 0 || b[0] == 0 {
			break
		}
		out = append(out, b[0])
	}
	return string(out)
}

// Parse 解析源码为 AST。langID 为 wasm 内语言下标（用 LangID 取得）。
// 解析失败（ABI 不兼容 / 空文件 / 内存不足）返回错误。
func (r *Runtime) Parse(langID int, src []byte) (*Tree, error) {
	if langID < 0 || langID >= len(r.langNames) {
		return nil, fmt.Errorf("非法语言 id: %d", langID)
	}
	if len(src) == 0 {
		return &Tree{Root: -1}, nil
	}
	inst := r.acquire()
	defer r.release(inst)

	srcPtr := callU32(inst, expAlloc, uint64(len(src)))
	if srcPtr == 0 {
		return nil, fmt.Errorf("wasm 分配源码缓冲失败")
	}
	defer inst.free.Call(r.ctx, srcPtr)
	if ok := inst.mem.Write(uint32(srcPtr), src); !ok {
		return nil, fmt.Errorf("写入 wasm 内存失败")
	}
	slot := callU32(inst, expAlloc, 4)
	if slot == 0 {
		return nil, fmt.Errorf("wasm 分配输出槽失败")
	}
	defer inst.free.Call(r.ctx, slot)

	res, err := inst.parse.Call(r.ctx, uint64(langID), srcPtr, uint64(len(src)), slot)
	if err != nil {
		return nil, fmt.Errorf("tsa_parse_dump 调用失败: %w", err)
	}
	if len(res) == 0 || res[0] == 0 {
		return nil, fmt.Errorf("解析失败（语法 ABI 与运行时可能不兼容）")
	}
	dumpLen := uint32(res[0])
	slotBytes, _ := inst.mem.Read(uint32(slot), 4)
	if len(slotBytes) < 4 {
		return nil, fmt.Errorf("读取输出槽失败")
	}
	outPtr := binary.LittleEndian.Uint32(slotBytes)
	if outPtr == 0 {
		return nil, fmt.Errorf("wasm 返回空 dump 指针")
	}
	defer inst.free.Call(r.ctx, uint64(outPtr))

	dump, ok := inst.mem.Read(outPtr, dumpLen)
	if !ok {
		return nil, fmt.Errorf("读取 dump 失败（len=%d）", dumpLen)
	}
	return decodeDump(dump)
}

// decodeDump 解析 shim 输出的扁平 AST 二进制格式（见 tools/tsaudit_shim.c 顶部说明）
func decodeDump(d []byte) (*Tree, error) {
	if len(d) < 12 {
		return nil, fmt.Errorf("dump 过短: %d", len(d))
	}
	if binary.LittleEndian.Uint32(d[0:]) != 0x54534131 {
		return nil, fmt.Errorf("dump magic 不匹配")
	}
	cnt := int(binary.LittleEndian.Uint32(d[4:]))
	strCnt := int(binary.LittleEndian.Uint32(d[8:]))
	off := 12
	if cnt < 0 || strCnt < 0 || off+cnt*40 > len(d) {
		return nil, fmt.Errorf("dump 头非法: nodes=%d strs=%d", cnt, strCnt)
	}
	raw := d[off : off+cnt*40]
	off += cnt * 40

	strs := make([]string, strCnt)
	for i := 0; i < strCnt; i++ {
		if off+4 > len(d) {
			return nil, fmt.Errorf("字符串表越界")
		}
		n := int(binary.LittleEndian.Uint32(d[off:]))
		off += 4
		if off+n > len(d) {
			return nil, fmt.Errorf("字符串越界")
		}
		strs[i] = string(d[off : off+n])
		off += n
	}
	strAt := func(id uint32) string {
		if id == 0xFFFFFFFF || int(id) >= len(strs) {
			return ""
		}
		return strs[id]
	}

	t := &Tree{Nodes: make([]Node, cnt), Root: -1}
	for i := 0; i < cnt; i++ {
		b := raw[i*40:]
		u := func(k int) uint32 { return binary.LittleEndian.Uint32(b[k*4:]) }
		flags := u(8)
		t.Nodes[i] = Node{
			Kind:     strAt(u(0)),
			Parent:   int32(u(1)),
			Start:    u(2),
			End:      u(3),
			StartRow: u(4),
			StartCol: u(5),
			EndRow:   u(6),
			EndCol:   u(7),
			Named:    flags&1 != 0,
			Error:    flags&2 != 0,
			Missing:  flags&4 != 0,
			Field:    strAt(u(9)),
		}
		if t.Nodes[i].Parent < 0 {
			t.Root = int32(i)
		}
	}
	t.Children = make([][]int32, cnt)
	for i := 0; i < cnt; i++ {
		p := t.Nodes[i].Parent
		if p >= 0 && int(p) < cnt {
			t.Children[p] = append(t.Children[p], int32(i))
		}
	}
	// 防御性校正：子节点按源码顺序排序。实参↔形参按下标映射、语句"最后写生效"等语义
	// 都依赖子节点顺序；shim 已保证顺序，这里再兜一层防止 dump 生成端变化引入错序。
	for p := range t.Children {
		kids := t.Children[p]
		if len(kids) > 1 {
			sort.SliceStable(kids, func(a, b int) bool {
				return t.Nodes[kids[a]].Start < t.Nodes[kids[b]].Start
			})
		}
	}
	return t, nil
}
