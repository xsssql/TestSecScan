package confType

// 内置「全量目录扫描模版」的固定身份（2026-09-17 新增，与控制器 common.DefaultPathScanTpl* 镜像）
//
// 该模版的 Name 走语言键（中文"内置全量目录扫描模版"、英文另一套文案），随语言变化，
// 故绑定一律用固定编号 DefaultPathScanTplId；特权漏洞「目录扫描探测」（vuln-000016）默认引用它，
// 可在 GUI「专项漏洞规则」里改成其它模版编号。控制器启动时若发现该模版缺失会自动重建并回写编号。
const (
	DefaultPathScanTplIde  = "path-00000000-0000-0000-0000-00000default"
	DefaultPathScanTplId   = 1
	DefaultPathScanTplFile = "default.json"
	// DefaultPathScanTplName 内置模版文件名（不含 .json 后缀）——节点按文件名读本地模版时用
	DefaultPathScanTplName = "default"
)

// PathScanTemplate 目录扫描模版,所以模版保存路径为: GetDIr()+"/scan-poc/cn/pathScanTemplate/"
type PathScanTemplate struct {
	Id             int            `json:"Id"  yaml:"Id"`                         //编号
	PathTplIde     string         `json:"PathTplIde"  yaml:"PathTplIde"`         //目录扫描模版唯一标识符
	Selected       bool           `json:"Selected"  yaml:"Selected"`             //是否选中
	Name           string         `json:"Name"  yaml:"Name"`                     //模版名称
	Category       string         `json:"Category"  yaml:"Category"`             //模版类型
	PathCount      int            `json:"PathCount"  yaml:"PathCount"`           //目录字典总数
	Status         string         `json:"Status"  yaml:"Status"`                 //状态 启用=Enable
	SearchText     string         `json:"Search"  yaml:"Search"`                 //被搜索的拼接文本
	ConfigPathData PathScanConfig `json:"ConfigPathData"  yaml:"ConfigPathData"` //目录扫描 基本配置
}

// PathScanConfig 目录扫描基本配置
type PathScanConfig struct {
	ScanMode       string   `json:"ScanMode"  yaml:"ScanMode"`             //扫描模式 webRoot=网站根目录、recursive=递归子目录
	RequestMethod  string   `json:"RequestMethod"  yaml:"RequestMethod"`   //请求方式 Head、GET、POST
	Timeout        int      `json:"Timeout"  yaml:"Timeout"`               //超时时间 单位秒
	StatusCodes    []string `json:"StatusCodes"  yaml:"StatusCodes"`       //保存状态码 "200", "403", "500", "501"
	ScanDictionary []string `json:"ScanDictionary"  yaml:"ScanDictionary"` //扫描的字典类型 dir、java、other、php、jsp、aspx 下方Paths里面的DictType是否使用取决于这个字典类型里面是否勾选
	Paths          []Paths  `json:"Paths"  yaml:"Paths"`                   //扫描的路径 真正拼接的路径
}

// Paths 扫描的实际路径
type Paths struct {
	Selected bool   `json:"Selected"  yaml:"Selected"` //是否选中
	Path     string `json:"Path"  yaml:"Path"`         //实际扫描的路径
	DictType string `json:"DictType"  yaml:"DictType"` //字典类型 dir、java、other、php、jsp、aspx
}

// DelPathScanTemplate 批量删除路径扫描模板
type DelPathScanTemplate struct {
	PathTplIdes []string `json:"PathTplIdes"  yaml:"PathTplIdes"`
}
