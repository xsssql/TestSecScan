package confType

import (
	"errors"
	"fmt"
	T "github.com/xsssql/tools/tools"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"strings"
)

// 注意此处读的仅支持配置文件,如果是POC需要重新定义路径 GConf.YamlFile 读取 YAML 文件，返回 yaml.Node（保留注释）
func readYamlFile() (*yaml.Node, error) {
	file, err := os.ReadFile(GConf.YamlFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// 文件不存在，返回空文档节点
			node := &yaml.Node{
				Kind: yaml.DocumentNode,
				Content: []*yaml.Node{
					{Kind: yaml.MappingNode},
				},
			}
			return node, nil
		}
		return nil, err
	}

	var node yaml.Node
	if len(file) > 0 {
		if err := yaml.Unmarshal(file, &node); err != nil {
			return nil, err
		}
		return &node, nil
	}

	// 空文件，返回空文档节点
	node = yaml.Node{
		Kind: yaml.DocumentNode,
		Content: []*yaml.Node{
			{Kind: yaml.MappingNode},
		},
	}
	return &node, nil
}

// 保存 yaml.Node 到 YAML 文件（保留注释）
func saveYamlFile(node *yaml.Node) error {
	bytes, err := yaml.Marshal(node)
	if err != nil {
		return err
	}

	// 确保目录存在
	dir := filepath.Dir(GConf.YamlFile)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	return os.WriteFile(GConf.YamlFile, bytes, 0644)
}

// 通过 "a.b.c" 取值（操作 yaml.Node，保留注释）
func getNodeValue(node *yaml.Node, key string) (interface{}, bool) {
	keys := strings.Split(key, ".")
	current := node

	// 如果是 DocumentNode，获取第一个内容节点（通常是 MappingNode）
	if current.Kind == yaml.DocumentNode && len(current.Content) > 0 {
		current = current.Content[0]
	}

	for _, k := range keys {
		if current.Kind != yaml.MappingNode {
			return nil, false
		}

		// 遍历键值对（每两个节点一组：key, value）
		found := false
		for i := 0; i < len(current.Content); i += 2 {
			if current.Content[i].Value == k {
				current = current.Content[i+1]
				found = true
				break
			}
		}

		if !found {
			return nil, false
		}
	}

	// 将 yaml.Node 转换为 Go 值
	var result interface{}
	if err := current.Decode(&result); err != nil {
		return nil, false
	}
	return result, true
}

// 通过 "a.b.c" 写值（操作 yaml.Node，保留注释）
func setNodeValue(node *yaml.Node, key string, value interface{}) error {
	keys := strings.Split(key, ".")
	current := node

	// 如果是 DocumentNode，获取第一个内容节点
	if current.Kind == yaml.DocumentNode && len(current.Content) > 0 {
		current = current.Content[0]
	}

	// 确保根节点是 MappingNode
	if current.Kind != yaml.MappingNode {
		return fmt.Errorf("root node is not a mapping")
	}

	// 遍历路径，直到倒数第二个key
	for i := 0; i < len(keys)-1; i++ {
		k := keys[i]
		found := false

		// 查找当前层级的key
		for j := 0; j < len(current.Content); j += 2 {
			if current.Content[j].Value == k {
				current = current.Content[j+1]
				found = true
				break
			}
		}

		if !found {
			// 创建新的中间节点
			keyNode := &yaml.Node{
				Kind:  yaml.ScalarNode,
				Value: k,
			}
			valueNode := &yaml.Node{
				Kind: yaml.MappingNode,
			}
			current.Content = append(current.Content, keyNode, valueNode)
			current = valueNode
		} else if current.Kind != yaml.MappingNode {
			// 如果找到的节点不是 MappingNode，替换为 MappingNode
			current.Kind = yaml.MappingNode
			current.Content = nil
		}
	}

	// 处理最后一个key
	lastKey := keys[len(keys)-1]
	found := false
	for j := 0; j < len(current.Content); j += 2 {
		if current.Content[j].Value == lastKey {
			// 找到已存在的key，更新value（保留原有的注释）
			valueNode := current.Content[j+1]

			// 将新值编码到节点中
			var newNode yaml.Node
			if err := newNode.Encode(value); err != nil {
				return err
			}

			// 保留原有的注释
			newNode.HeadComment = valueNode.HeadComment
			newNode.LineComment = valueNode.LineComment
			newNode.FootComment = valueNode.FootComment

			current.Content[j+1] = &newNode
			found = true
			break
		}
	}

	if !found {
		// 添加新的键值对
		keyNode := &yaml.Node{
			Kind:  yaml.ScalarNode,
			Value: lastKey,
		}
		var valueNode yaml.Node
		if err := valueNode.Encode(value); err != nil {
			return err
		}
		current.Content = append(current.Content, keyNode, &valueNode)
	}

	return nil
}

// GetYaml : 读取配置项，不存在则写入默认值
func GetYaml(key string, defaultVal interface{}) interface{} {
	// 先加读锁
	YamlLock.RLock()
	node, err := readYamlFile()

	if err != nil {
		YamlLock.RUnlock()
		LogDebug(LogOption{LangKey: "scan.Yaml-01"}, "", err)
		return defaultVal
	}

	if val, ok := getNodeValue(node, key); ok {
		YamlLock.RUnlock()
		return val
	}
	YamlLock.RUnlock()

	// 需要写入默认值 -> 升级为写锁
	YamlLock.Lock()
	defer YamlLock.Unlock()

	// 重新读取，避免在释放读锁和加写锁期间有其他写入
	node, err = readYamlFile()
	if err != nil {
		LogDebug(LogOption{LangKey: "scan.Yaml-01"}, "", err)
		return defaultVal
	}
	if val, ok := getNodeValue(node, key); ok {
		return val
	}

	if defaultVal != nil {
		if err := setNodeValue(node, key, defaultVal); err != nil {
			LogDebug(LogOption{LangKey: "scan.Yaml-02"}, "", err)
			return defaultVal
		}
		if err := saveYamlFile(node); err != nil {
			LogDebug(LogOption{LangKey: "scan.Yaml-03"}, "", err)
			return defaultVal
		}
	}

	return defaultVal
}

// GetYamlStr : 读取配置项，不存在则写入默认值,默认返回string类型
func GetYamlStr(key string, defaultVal interface{}) string {
	// 先加读锁
	YamlLock.RLock()
	node, err := readYamlFile()
	if err != nil {
		YamlLock.RUnlock()
		LogDebug(LogOption{LangKey: "scan.Yaml-01"}, "", err)
		return T.ToStr(defaultVal)
	}

	if val, ok := getNodeValue(node, key); ok {
		YamlLock.RUnlock()
		return T.ToStr(val)
	}
	YamlLock.RUnlock()

	// 需要写入默认值 -> 升级为写锁
	YamlLock.Lock()
	defer YamlLock.Unlock()

	// 重新读取，避免在释放读锁和加写锁期间有其他写入
	node, err = readYamlFile()
	if err != nil {
		LogDebug(LogOption{LangKey: "scan.Yaml-01"}, "", err)
		return T.ToStr(defaultVal)
	}

	if val, ok := getNodeValue(node, key); ok {
		return T.ToStr(val)
	}

	if err := setNodeValue(node, key, defaultVal); err != nil {
		LogDebug(LogOption{LangKey: "scan.Yaml-02"}, "", err)
		return T.ToStr(defaultVal)
	}
	if err := saveYamlFile(node); err != nil {
		LogDebug(LogOption{LangKey: "scan.Yaml-03"}, "", err)
		return T.ToStr(defaultVal)
	}

	return T.ToStr(defaultVal)
}

// GetYamlInterface : 读取配置项，返回原始interface{}类型（用于读取数组、对象等复杂类型）
func GetYamlInterface(key string, defaultVal interface{}) interface{} {
	YamlLock.RLock()
	defer YamlLock.RUnlock()

	node, err := readYamlFile()
	if err != nil {
		LogDebug(LogOption{LangKey: "scan.Yaml-01"}, "", err)
		return defaultVal
	}

	if val, ok := getNodeValue(node, key); ok {
		return val
	}

	return defaultVal
}

// SetYaml 写配置项
func SetYaml(key string, value interface{}) error {
	YamlLock.Lock()
	defer YamlLock.Unlock()

	node, err := readYamlFile()
	if err != nil {
		return err
	}

	if err := setNodeValue(node, key, value); err != nil {
		return err
	}
	return saveYamlFile(node)
}
