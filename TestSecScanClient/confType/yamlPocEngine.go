package confType

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

var yamlLock sync.RWMutex

// YamlPocSave 结构体直接保存为Yaml文件
// 结构体 -> YAML文件（保留已有注释）
func YamlPocSave(
	path string,
	data interface{},
	defaultComments map[string]string,
) error {
	yamlLock.Lock()
	defer yamlLock.Unlock()
	//-----------------------------------------
	// 1. 编码新结构体
	//-----------------------------------------
	var newRoot yaml.Node
	err := newRoot.Encode(data)
	if err != nil {
		return err
	}

	//-----------------------------------------
	// 2. 设置默认注释
	//-----------------------------------------
	rootMap := getRootMapNode(&newRoot)
	applyCommentsRecursive(
		rootMap,
		"",
		defaultComments,
	)

	//-----------------------------------------
	// 3. 如果文件存在
	//    读取旧注释覆盖
	//-----------------------------------------
	if _, err := os.Stat(path); err == nil {
		oldData, err := os.ReadFile(path)
		if err == nil {

			var oldRoot yaml.Node

			if yaml.Unmarshal(oldData, &oldRoot) == nil {

				oldMap := getRootMapNode(&oldRoot)

				overrideComments(
					oldMap,
					rootMap,
				)
			}
		}
	}

	//-----------------------------------------
	// 4. 输出 YAML
	//-----------------------------------------

	var buf bytes.Buffer
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	err = encoder.Encode(&newRoot)
	if err != nil {
		return err
	}

	return os.WriteFile(path, buf.Bytes(), 0644)
}

// YamlPocRead 读yaml文件到结构体
// YAML文件 -> Struct
func YamlPocRead(
	path string,
	out interface{},
	aesKey []byte,
) error {

	yamlLock.RLock()
	defer yamlLock.RUnlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	aesData, err := AesDecryptGCM(data, aesKey)
	if err != nil {
		return err
	}

	return yaml.Unmarshal(aesData, out)
}

// 获取根 MappingNode
func getRootMapNode(root *yaml.Node) *yaml.Node {

	if root.Kind == yaml.DocumentNode &&
		len(root.Content) > 0 {

		return root.Content[0]
	}

	return root
}

// 递归设置默认注释
func applyCommentsRecursive(
	node *yaml.Node,
	parentPath string,
	comments map[string]string,
) {

	if node == nil {
		return
	}

	if node.Kind != yaml.MappingNode {
		return
	}

	for i := 0; i < len(node.Content); i += 2 {

		keyNode := node.Content[i]
		valueNode := node.Content[i+1]

		path := keyNode.Value

		if parentPath != "" {
			path = parentPath + "." + path
		}

		//---------------------------------
		// 设置注释
		//---------------------------------
		if comments != nil {
			if comment, ok := comments[path]; ok {
				comment = strings.TrimSpace(comment)
				// 空注释不写
				if comment != "" {
					// 只设置默认注释
					if keyNode.HeadComment == "" {
						keyNode.HeadComment = comment
					}
				}
			}
		}

		//---------------------------------
		// 递归子节点
		//---------------------------------

		applyCommentsRecursive(
			valueNode,
			path,
			comments,
		)
	}
}

// 用旧 YAML 注释覆盖新 YAML
func overrideComments(
	oldNode *yaml.Node,
	newNode *yaml.Node,
) {

	if oldNode == nil || newNode == nil {
		return
	}

	if oldNode.Kind != yaml.MappingNode ||
		newNode.Kind != yaml.MappingNode {
		return
	}

	oldMap := make(map[string]*yaml.Node)

	for i := 0; i < len(oldNode.Content); i += 2 {

		key := oldNode.Content[i]
		oldMap[key.Value] = key
	}

	for i := 0; i < len(newNode.Content); i += 2 {

		newKey := newNode.Content[i]
		newVal := newNode.Content[i+1]

		if oldKey, ok := oldMap[newKey.Value]; ok {

			//---------------------------------
			// 保留旧注释
			//---------------------------------

			if oldKey.HeadComment != "" {
				newKey.HeadComment = oldKey.HeadComment
			}

			if oldKey.LineComment != "" {
				newKey.LineComment = oldKey.LineComment
			}

			//---------------------------------
			// 递归子节点
			//---------------------------------

			oldVal := findValueNode(
				oldNode,
				oldKey.Value,
			)

			overrideComments(
				oldVal,
				newVal,
			)
		}
	}
}

// 查找 value node
func findValueNode(
	node *yaml.Node,
	key string,
) *yaml.Node {

	if node == nil ||
		node.Kind != yaml.MappingNode {
		return nil
	}

	for i := 0; i < len(node.Content); i += 2 {

		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}

	return nil
}

// StructToMap
// 用于后期扩展
func StructToMap(v interface{}) map[string]interface{} {

	result := make(map[string]interface{})

	val := reflect.ValueOf(v)

	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}

	typ := val.Type()

	for i := 0; i < val.NumField(); i++ {

		field := typ.Field(i)

		yamlTag := field.Tag.Get("yaml")

		if yamlTag == "" {
			continue
		}

		yamlTag = strings.Split(yamlTag, ",")[0]

		result[yamlTag] = val.Field(i).Interface()
	}

	return result
}
