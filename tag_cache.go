package mapstructure

import (
	"reflect"
	"strings"
	"sync"
)

type structTagCacheKey struct {
	structType reflect.Type
	index      int
	tagName    string
}

type structTagInfo struct {
	name     string
	squash   bool
	remain   bool
	required bool
}

var structTagCache sync.Map

func cachedStructTagInfo(structType reflect.Type, index int, fieldType reflect.StructField, tagName string) structTagInfo {
	key := structTagCacheKey{
		structType: structType,
		index:      index,
		tagName:    tagName,
	}
	if cached, ok := structTagCache.Load(key); ok {
		return cached.(structTagInfo)
	}

	info := structTagInfo{name: fieldType.Name}
	tagParts := strings.Split(fieldType.Tag.Get(tagName), ",")
	if tagParts[0] != "" {
		info.name = tagParts[0]
	}
	for _, tag := range tagParts[1:] {
		switch strings.TrimSpace(tag) {
		case "squash":
			info.squash = true
		case "remain":
			info.remain = true
		case "required":
			info.required = true
		}
	}

	structTagCache.Store(key, info)
	return info
}
