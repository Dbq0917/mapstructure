package mapstructure

import (
	"reflect"
	"sync"
)

type plannedStructField struct {
	field    reflect.StructField
	index    int
	name     string
	required bool
	remain   bool
}

type plannedStruct struct {
	fields      []plannedStructField
	remainIndex int
}

type structPlanCacheKey struct {
	structType   reflect.Type
	tagName      string
	globalSquash bool
}

var simpleStructPlanCache sync.Map

func simpleStructPlan(structType reflect.Type, tagName string, globalSquash bool) *plannedStruct {
	key := structPlanCacheKey{
		structType:   structType,
		tagName:      tagName,
		globalSquash: globalSquash,
	}
	if cached, ok := simpleStructPlanCache.Load(key); ok {
		return cached.(*plannedStruct)
	}

	plan := &plannedStruct{remainIndex: -1}
	for i := 0; i < structType.NumField(); i++ {
		fieldType := structType.Field(i)
		tagInfo := cachedStructTagInfo(structType, i, fieldType, tagName)

		if tagInfo.squash {
			return nil
		}
		if globalSquash && fieldType.Anonymous {
			switch fieldType.Type.Kind() {
			case reflect.Struct, reflect.Ptr:
				return nil
			}
		}

		plannedField := plannedStructField{
			field:    fieldType,
			index:    i,
			name:     tagInfo.name,
			required: tagInfo.required,
			remain:   tagInfo.remain,
		}
		if tagInfo.remain {
			plan.remainIndex = i
		}
		plan.fields = append(plan.fields, plannedField)
	}

	simpleStructPlanCache.Store(key, plan)
	return plan
}
