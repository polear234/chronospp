package interpreter

import (
	"encoding/json"
	"fmt"

	"chronospp/object"
)

// objectToGo 把 Chronos 对象转成 Go 的 any（用于 JSON 序列化）
func objectToGo(o object.Object) any {
	switch v := o.(type) {
	case *object.Integer:
		return v.Value
	case *object.Float:
		return v.Value
	case *object.String:
		return v.Value
	case *object.Boolean:
		return v.Value
	case *object.Array:
		out := make([]any, len(v.Elements))
		for i, e := range v.Elements {
			out[i] = objectToGo(e)
		}
		return out
	case *object.Hash:
		m := map[string]any{}
		for _, pair := range v.Pairs {
			k := pair.Key.Inspect()
			m[k] = objectToGo(pair.Value)
		}
		return m
	}
	return nil
}

// jsonToObject 把 JSON 文本转成 Chronos 对象
func jsonToObject(text string) object.Object {
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return newError("JSON 解析失败: %v", err)
	}
	return goToObject(v)
}

func goToObject(v any) object.Object {
	switch x := v.(type) {
	case nil:
		return NIL
	case bool:
		return nativeBool(x)
	case float64:
		// 整数就返回整数
		if x == float64(int64(x)) {
			return &object.Integer{Value: int64(x)}
		}
		return &object.Float{Value: x}
	case string:
		return &object.String{Value: x}
	case []any:
		elems := make([]object.Object, len(x))
		for i, e := range x {
			elems[i] = goToObject(e)
		}
		return &object.Array{Elements: elems}
	case map[string]any:
		pairs := map[object.HashKey]object.HashPair{}
		for k, val := range x {
			key := &object.String{Value: k}
			pairs[key.HashKey()] = object.HashPair{Key: key, Value: goToObject(val)}
		}
		return &object.Hash{Pairs: pairs}
	}
	return &object.String{Value: fmt.Sprint(v)}
}
