package interpreter

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"chronospp/object"
)

// numArg 取单个数参数
func numArg(args []object.Object, name string) (float64, bool) {
	if len(args) != 1 {
		return 0, false
	}
	return toFloat(args[0])
}

// builtins 全局内置函数
var builtins = map[string]*object.Builtin{
	"print": {
		Fn: func(args ...object.Object) object.Object {
			parts := make([]string, 0, len(args))
			for _, arg := range args {
				if arg == nil {
					parts = append(parts, "nil")
					continue
				}
				parts = append(parts, arg.Inspect())
			}
			fmt.Fprintln(outputWriter, strings.Join(parts, " "))
			return NIL
		},
	},
	"input": {
		Fn: func(args ...object.Object) object.Object {
			prompt := ""
			if len(args) > 0 {
				prompt = args[0].Inspect()
			}
			return &object.String{Value: ReadInput(prompt)}
		},
	},

	// inputInt / inputFloat：直接读成数字，省去手动转换
	"inputInt": {
		Fn: func(args ...object.Object) object.Object {
			prompt := ""
			if len(args) > 0 {
				prompt = args[0].Inspect()
			}
			raw := strings.TrimSpace(ReadInput(prompt))
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return newError("inputInt: 无法解析整数 %q", raw)
			}
			return &object.Integer{Value: n}
		},
	},

	"inputFloat": {
		Fn: func(args ...object.Object) object.Object {
			prompt := ""
			if len(args) > 0 {
				prompt = args[0].Inspect()
			}
			raw := strings.TrimSpace(ReadInput(prompt))
			f, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				return newError("inputFloat: 无法解析浮点数 %q", raw)
			}
			return &object.Float{Value: f}
		},
	},

	"println": {
		Fn: func(args ...object.Object) object.Object {
			parts := make([]string, 0, len(args))
			for _, arg := range args {
				if arg == nil {
					parts = append(parts, "nil")
					continue
				}
				parts = append(parts, arg.Inspect())
			}
			fmt.Fprintln(outputWriter, strings.Join(parts, " "))
			return NIL
		},
	},
	"len": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("len expects 1 argument, got %d", len(args))
			}
			switch arg := args[0].(type) {
			case *object.String:
				return &object.Integer{Value: int64(len([]rune(arg.Value)))}
			case *object.Array:
				return &object.Integer{Value: int64(len(arg.Elements))}
			case *object.Hash:
				arg.RLock()
				n := len(arg.Pairs)
				arg.RUnlock()
				return &object.Integer{Value: int64(n)}
			case *object.Range:
				return &object.Integer{Value: arg.Len()}
			default:
				return newError("len not supported on %s", args[0].Type())
			}
		},
	},
	"push": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newError("push expects 2 arguments, got %d", len(args))
			}
			arr, ok := args[0].(*object.Array)
			if !ok {
				return newError("push requires array, got %s", args[0].Type())
			}
			arr.Elements = append(arr.Elements, args[1])
			return arr
		},
	},
	"pop": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("pop expects 1 argument, got %d", len(args))
			}
			arr, ok := args[0].(*object.Array)
			if !ok {
				return newError("pop requires array, got %s", args[0].Type())
			}
			if len(arr.Elements) == 0 {
				return NIL
			}
			arr.Lock()
			last := arr.Elements[len(arr.Elements)-1]
			arr.Elements = arr.Elements[:len(arr.Elements)-1]
			arr.Unlock()
			return last
		},
	},
	"shift": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("shift expects 1 argument, got %d", len(args))
			}
			arr, ok := args[0].(*object.Array)
			if !ok {
				return newError("shift requires array, got %s", args[0].Type())
			}
			if len(arr.Elements) == 0 {
				return NIL
			}
			arr.Lock()
			first := arr.Elements[0]
			arr.Elements = arr.Elements[1:]
			arr.Unlock()
			return first
		},
	},
	"unshift": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newError("unshift expects 2 arguments, got %d", len(args))
			}
			arr, ok := args[0].(*object.Array)
			if !ok {
				return newError("unshift requires array, got %s", args[0].Type())
			}
			arr.Elements = append([]object.Object{args[1]}, arr.Elements...)
			return arr
		},
	},
	"keys": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("keys expects 1 argument, got %d", len(args))
			}
			hash, ok := args[0].(*object.Hash)
			if !ok {
				return newError("keys requires hash, got %s", args[0].Type())
			}
			hash.RLock()
			defer hash.RUnlock()
			keys := make([]object.Object, 0, len(hash.Pairs))
			for _, pair := range hash.Pairs {
				keys = append(keys, pair.Key)
			}
			return &object.Array{Elements: keys}
		},
	},
	"values": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("values expects 1 argument, got %d", len(args))
			}
			hash, ok := args[0].(*object.Hash)
			if !ok {
				return newError("values requires hash, got %s", args[0].Type())
			}
			hash.RLock()
			defer hash.RUnlock()
			values := make([]object.Object, 0, len(hash.Pairs))
			for _, pair := range hash.Pairs {
				values = append(values, pair.Value)
			}
			return &object.Array{Elements: values}
		},
	},
	"type": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("type expects 1 argument, got %d", len(args))
			}
			return &object.String{Value: string(args[0].Type())}
		},
	},
	"int": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("int expects 1 argument, got %d", len(args))
			}
			switch arg := args[0].(type) {
			case *object.Integer:
				return arg
			case *object.Float:
				return &object.Integer{Value: int64(arg.Value)}
			case *object.Boolean:
				if arg.Value {
					return &object.Integer{Value: 1}
				}
				return &object.Integer{Value: 0}
			case *object.String:
				if v, err := strconv.ParseInt(strings.TrimSpace(arg.Value), 10, 64); err == nil {
					return &object.Integer{Value: v}
				}
				return newError("cannot convert %q to int", arg.Value)
			default:
				return newError("cannot convert %s to int", args[0].Type())
			}
		},
	},
	"float": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("float expects 1 argument, got %d", len(args))
			}
			switch arg := args[0].(type) {
			case *object.Integer:
				return &object.Float{Value: float64(arg.Value)}
			case *object.Float:
				return arg
			case *object.String:
				if v, err := strconv.ParseFloat(strings.TrimSpace(arg.Value), 64); err == nil {
					return &object.Float{Value: v}
				}
				return newError("cannot convert %q to float", arg.Value)
			default:
				return newError("cannot convert %s to float", args[0].Type())
			}
		},
	},
	"str": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("str expects 1 argument, got %d", len(args))
			}
			if s, ok := args[0].(*object.String); ok {
				return s
			}
			return &object.String{Value: args[0].Inspect()}
		},
	},
	// bool(x) 真值转换，规则与逻辑运算一致：
	// 0 / 0.0 / "" / 空列表 / 空字典 / nil 为 false，其余为 true
	"bool": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("bool expects 1 argument, got %d", len(args))
			}
			switch v := args[0].(type) {
			case *object.Boolean:
				return v
			case *object.Integer:
				return nativeBoolToBooleanObject(v.Value != 0)
			case *object.Float:
				return nativeBoolToBooleanObject(v.Value != 0)
			case *object.String:
				return nativeBoolToBooleanObject(v.Value != "")
			case *object.BigInt:
				return nativeBoolToBooleanObject(v.Value.Sign() != 0)
			case *object.BigFloat:
				return nativeBoolToBooleanObject(v.Value.Sign() != 0)
			case *object.Array:
				return nativeBoolToBooleanObject(len(v.Elements) > 0)
			case *object.Hash:
				v.RLock()
				empty := len(v.Pairs) == 0
				v.RUnlock()
				return nativeBoolToBooleanObject(!empty)
			case *object.Nil:
				return FALSE
			default:
				return TRUE
			}
		},
	},

	// string 是 str 的别名：两种写法都支持
	// （C++ 风格 string(x) 和短名 str(x)，包含 string 类型转换的语义）
	"string": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("string expects 1 argument, got %d", len(args))
			}
			if s, ok := args[0].(*object.String); ok {
				return s
			}
			return &object.String{Value: args[0].Inspect()}
		},
	},
	// unique(arr) 去重，保持首次出现顺序
	"unique": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("unique expects 1 argument, got %d", len(args))
			}
			a, ok := args[0].(*object.Array)
			if !ok {
				return newError("unique 的参数必须是数组，收到 %s", args[0].Type())
			}
			out := make([]object.Object, 0, len(a.Elements))
			for _, e := range a.Elements {
				dup := false
				for _, seen := range out {
					if objectsEqual(seen, e) {
						dup = true
						break
					}
				}
				if !dup {
					out = append(out, e)
				}
			}
			return &object.Array{Elements: out}
		},
	},

	// flatten(arr) 展平一层嵌套数组
	"flatten": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("flatten expects 1 argument, got %d", len(args))
			}
			a, ok := args[0].(*object.Array)
			if !ok {
				return newError("flatten 的参数必须是数组，收到 %s", args[0].Type())
			}
			out := make([]object.Object, 0, len(a.Elements))
			for _, e := range a.Elements {
				if inner, ok := e.(*object.Array); ok {
					out = append(out, inner.Elements...)
				} else {
					out = append(out, e)
				}
			}
			return &object.Array{Elements: out}
		},
	},

	// zip(a, b, ...) 按最短长度组合成二维数组
	"zip": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) < 2 {
				return newError("zip 至少需要 2 个数组")
			}
			arrs := make([]*object.Array, 0, len(args))
			minLen := -1
			for _, a := range args {
				arr, ok := a.(*object.Array)
				if !ok {
					return newError("zip 的参数必须都是数组，收到 %s", a.Type())
				}
				arrs = append(arrs, arr)
				if minLen < 0 || len(arr.Elements) < minLen {
					minLen = len(arr.Elements)
				}
			}
			out := make([]object.Object, 0, minLen)
			for i := 0; i < minLen; i++ {
				row := make([]object.Object, 0, len(arrs))
				for _, a := range arrs {
					a.RLock()
					row = append(row, a.Elements[i])
					a.RUnlock()
				}
				out = append(out, &object.Array{Elements: row})
			}
			return &object.Array{Elements: out}
		},
	},

	// enumerate(arr[, start]) 生成 [[下标, 值], ...]，类似 Python
	"enumerate": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) < 1 || len(args) > 2 {
				return newError("enumerate expects 1-2 arguments, got %d", len(args))
			}
			a, ok := args[0].(*object.Array)
			if !ok {
				return newError("enumerate 的参数必须是数组，收到 %s", args[0].Type())
			}
			start := int64(0)
			if len(args) == 2 {
				if v, ok := args[1].(*object.Integer); ok {
					start = v.Value
				}
			}
			out := make([]object.Object, 0, len(a.Elements))
			for i, e := range a.Elements {
				out = append(out, &object.Array{Elements: []object.Object{
					&object.Integer{Value: start + int64(i)}, e,
				}})
			}
			return &object.Array{Elements: out}
		},
	},

	// sum(arr) 求和，数字类型自动处理
	"sum": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("sum expects 1 argument, got %d", len(args))
			}
			a, ok := args[0].(*object.Array)
			if !ok {
				return newError("sum 的参数必须是数组，收到 %s", args[0].Type())
			}
			allInt := true
			var iSum int64
			var fSum float64
			for _, e := range a.Elements {
				switch v := e.(type) {
				case *object.Integer:
					iSum += v.Value
					fSum += float64(v.Value)
				case *object.Float:
					allInt = false
					fSum += v.Value
				default:
					return newError("sum 只支持数字，收到 %s", e.Type())
				}
			}
			if allInt {
				return &object.Integer{Value: iSum}
			}
			return &object.Float{Value: fSum}
		},
	},

	// product(arr) 求积
	"product": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("product expects 1 argument, got %d", len(args))
			}
			a, ok := args[0].(*object.Array)
			if !ok {
				return newError("product 的参数必须是数组，收到 %s", args[0].Type())
			}
			allInt := true
			var iProd int64 = 1
			var fProd float64 = 1
			for _, e := range a.Elements {
				switch v := e.(type) {
				case *object.Integer:
					iProd *= v.Value
					fProd *= float64(v.Value)
				case *object.Float:
					allInt = false
					fProd *= v.Value
				default:
					return newError("product 只支持数字，收到 %s", e.Type())
				}
			}
			if allInt {
				return &object.Integer{Value: iProd}
			}
			return &object.Float{Value: fProd}
		},
	},

	"range": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) < 1 || len(args) > 3 {
				return newError("range expects 1-3 arguments, got %d", len(args))
			}
			for _, a := range args {
				if _, ok := a.(*object.Integer); !ok {
					return newError("range arguments must be integers, got %s", a.Type())
				}
			}
			var start, end, step int64 = 0, 0, 1
			switch len(args) {
			case 1:
				end = args[0].(*object.Integer).Value
			case 2:
				start = args[0].(*object.Integer).Value
				end = args[1].(*object.Integer).Value
			case 3:
				start = args[0].(*object.Integer).Value
				end = args[1].(*object.Integer).Value
				step = args[2].(*object.Integer).Value
			}
			if step == 0 {
				return newError("range step cannot be zero")
			}
			// 惰性区间：不预先构造数组，for 循环直接按索引取值
			// 这样 range(100000000) 不会瞬间吃掉几个 G 内存
			return &object.Range{Start: start, End: end, Step: step}
		},
	},

	// ── 数学函数 ──
	"abs": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("abs expects 1 argument, got %d", len(args))
			}
			switch a := args[0].(type) {
			case *object.Integer:
				if a.Value < 0 {
					return &object.Integer{Value: -a.Value}
				}
				return a
			case *object.Float:
				if a.Value < 0 {
					return &object.Float{Value: -a.Value}
				}
				return a
			}
			return newError("abs expects a number, got %s", args[0].Type())
		},
	},

	"min": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) == 0 {
				return newError("min 至少需要 1 个参数")
			}
			// min(数组) 或 min(a, b, c)
			vals := args
			if len(args) == 1 {
				if arr, ok := args[0].(*object.Array); ok {
					vals = arr.Elements
					if len(vals) == 0 {
						return newError("min 不能用于空数组")
					}
				}
			}
			best := vals[0]
			bestF, ok := toFloat(best)
			if !ok {
				return newError("min 需要数字，收到 %s", best.Type())
			}
			for _, v := range vals[1:] {
				f, ok := toFloat(v)
				if !ok {
					return newError("min 需要数字，收到 %s", v.Type())
				}
				if f < bestF {
					bestF, best = f, v
				}
			}
			return best
		},
	},

	"max": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) == 0 {
				return newError("max 至少需要 1 个参数")
			}
			vals := args
			if len(args) == 1 {
				if arr, ok := args[0].(*object.Array); ok {
					vals = arr.Elements
					if len(vals) == 0 {
						return newError("max 不能用于空数组")
					}
				}
			}
			best := vals[0]
			bestF, ok := toFloat(best)
			if !ok {
				return newError("max 需要数字，收到 %s", best.Type())
			}
			for _, v := range vals[1:] {
				f, ok := toFloat(v)
				if !ok {
					return newError("max 需要数字，收到 %s", v.Type())
				}
				if f > bestF {
					bestF, best = f, v
				}
			}
			return best
		},
	},

	"floor": {
		Fn: func(args ...object.Object) object.Object {
			f, ok := numArg(args, "floor")
			if !ok {
				return newError("floor expects 1 number")
			}
			return &object.Integer{Value: int64(math.Floor(f))}
		},
	},

	"ceil": {
		Fn: func(args ...object.Object) object.Object {
			f, ok := numArg(args, "ceil")
			if !ok {
				return newError("ceil expects 1 number")
			}
			return &object.Integer{Value: int64(math.Ceil(f))}
		},
	},

	"round": {
		Fn: func(args ...object.Object) object.Object {
			f, ok := numArg(args, "round")
			if !ok {
				return newError("round expects 1 number")
			}
			return &object.Integer{Value: int64(math.Round(f))}
		},
	},

	"sqrt": {
		Fn: func(args ...object.Object) object.Object {
			f, ok := numArg(args, "sqrt")
			if !ok {
				return newError("sqrt expects 1 number")
			}
			if f < 0 {
				return newError("sqrt 不能对负数开方")
			}
			return &object.Float{Value: math.Sqrt(f)}
		},
	},

	"pow": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newError("pow expects 2 arguments")
			}
			a, ok1 := toFloat(args[0])
			b, ok2 := toFloat(args[1])
			if !ok1 || !ok2 {
				return newError("pow 需要两个数字")
			}
			return &object.Float{Value: math.Pow(a, b)}
		},
	},

	"random": {
		Fn: func(args ...object.Object) object.Object {
			// random()        → [0, 1) 浮点
			// random(n)       → [0, n) 整数
			// random(a, b)    → [a, b) 整数
			switch len(args) {
			case 0:
				return &object.Float{Value: RecordHook("random", rand.Float64)}
			case 1:
				n, ok := toFloat(args[0])
				if !ok || n <= 0 {
					return newError("random(n) 需要正数")
				}
				return &object.Integer{Value: int64(RecordHook("random_int", func() float64 {
					return float64(rand.Int63n(int64(n)))
				}))}
			case 2:
				a, ok1 := toFloat(args[0])
				b, ok2 := toFloat(args[1])
				if !ok1 || !ok2 || b <= a {
					return newError("random(a, b) 需要 b > a")
				}
				return &object.Integer{Value: int64(a) + int64(RecordHook("random_range", func() float64 {
					return float64(rand.Int63n(int64(b - a)))
				}))}
			}
			return newError("random 最多接受 2 个参数")
		},
	},

	// sleep(秒) — 当前任务阻塞等待，其它 start() 任务照常跑
	"sleep": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("sleep expects 1 argument (seconds), got %d", len(args))
			}
			var sec float64
			switch a := args[0].(type) {
			case *object.Integer:
				sec = float64(a.Value)
			case *object.Float:
				sec = a.Value
			default:
				return newError("sleep expects a number, got %s", args[0].Type())
			}
			if sec < 0 {
				return newError("sleep: 秒数不能为负")
			}
			// 阻塞期间释放 GIL：别的任务可以继续推进。
			// 这是 start() 并行的主要来源——一个任务在睡，别的任务在跑。
			// 只有确实持有 GIL 时才让出再拿回，避免无 GIL 场景锁住。
			held := object.TryReleaseGIL()
			time.Sleep(time.Duration(sec * float64(time.Second)))
			if held {
				object.AcquireGIL()
			}
			return NIL
		},
	},

	// now() — 当前时间戳（秒，Float）
	"now": {
		Fn: func(args ...object.Object) object.Object {
			return &object.Float{Value: RecordHook("now", func() float64 {
				return float64(time.Now().UnixNano()) / 1e9
			})}
		},
	},

	// elapsed(start) — 从 start 到现在过了多少秒
	"elapsed": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newError("elapsed expects 1 argument")
			}
			var start float64
			switch a := args[0].(type) {
			case *object.Integer:
				start = float64(a.Value)
			case *object.Float:
				start = a.Value
			default:
				return newError("elapsed expects a number, got %s", args[0].Type())
			}
			nowSec := float64(time.Now().UnixNano()) / 1e9
			return &object.Float{Value: nowSec - start}
		},
	},
}

// stringMethods 字符串对象的方法
var stringMethods = map[string]*object.Builtin{
	"length": {
		Fn: func(args ...object.Object) object.Object {
			s := args[0].(*object.String)
			return &object.Integer{Value: int64(len([]rune(s.Value)))}
		},
	},
	"upper": {
		Fn: func(args ...object.Object) object.Object {
			s := args[0].(*object.String)
			return &object.String{Value: strings.ToUpper(s.Value)}
		},
	},
	"lower": {
		Fn: func(args ...object.Object) object.Object {
			s := args[0].(*object.String)
			return &object.String{Value: strings.ToLower(s.Value)}
		},
	},
	"trim": {
		Fn: func(args ...object.Object) object.Object {
			s := args[0].(*object.String)
			return &object.String{Value: strings.TrimSpace(s.Value)}
		},
	},
	"contains": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newError("contains expects 1 argument")
			}
			s := args[0].(*object.String)
			sub, ok := args[1].(*object.String)
			if !ok {
				return newError("contains requires string argument")
			}
			return nativeBoolToBooleanObject(strings.Contains(s.Value, sub.Value))
		},
	},
	"split": {
		Fn: func(args ...object.Object) object.Object {
			s := args[0].(*object.String)
			sep := ""
			if len(args) >= 2 {
				if ss, ok := args[1].(*object.String); ok {
					sep = ss.Value
				}
			}
			parts := strings.Split(s.Value, sep)
			elems := make([]object.Object, 0, len(parts))
			for _, p := range parts {
				elems = append(elems, &object.String{Value: p})
			}
			return &object.Array{Elements: elems}
		},
	},
	"replace": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 3 {
				return newError("replace expects 2 arguments")
			}
			s := args[0].(*object.String)
			old, ok1 := args[1].(*object.String)
			newS, ok2 := args[2].(*object.String)
			if !ok1 || !ok2 {
				return newError("replace requires string arguments")
			}
			return &object.String{Value: strings.ReplaceAll(s.Value, old.Value, newS.Value)}
		},
	},

	// slice(start, end) 按字符切片（rune 安全，非字节）
	"slice": {
		Fn: func(args ...object.Object) object.Object {
			s, ok := args[0].(*object.String)
			if !ok {
				return newError("slice 的第一个参数必须是字符串")
			}
			runes := []rune(s.Value)
			n := int64(len(runes))
			var start, end int64 = 0, n
			if len(args) >= 2 {
				v, ok := args[1].(*object.Integer)
				if !ok {
					return newError("slice 的起始位置必须是整数")
				}
				start = v.Value
			}
			if len(args) >= 3 {
				v, ok := args[2].(*object.Integer)
				if !ok {
					return newError("slice 的结束位置必须是整数")
				}
				end = v.Value
			}
			// 负索引从末尾算
			if start < 0 {
				start += n
			}
			if end < 0 {
				end += n
			}
			if start < 0 {
				start = 0
			}
			if end > n {
				end = n
			}
			if start > end {
				start = end
			}
			return &object.String{Value: string(runes[start:end])}
		},
	},

	// indexOf(sub[, from]) 返回子串位置（按字符计），找不到返回 -1
	"indexOf": {
		Fn: func(args ...object.Object) object.Object {
			s, ok := args[0].(*object.String)
			if !ok {
				return newError("indexOf 的第一个参数必须是字符串")
			}
			if len(args) < 2 {
				return newError("indexOf 需要 1 个参数（要查找的子串）")
			}
			sub, ok := args[1].(*object.String)
			if !ok {
				return newError("indexOf 的子串必须是字符串")
			}
			from := 0
			if len(args) >= 3 {
				if v, ok := args[2].(*object.Integer); ok {
					from = int(v.Value)
				}
			}
			runes := []rune(s.Value)
			subRunes := []rune(sub.Value)
			if from < 0 {
				from = 0
			}
			if from > len(runes) {
				return &object.Integer{Value: -1}
			}
			// 在 rune 序列里查找
			for i := from; i+len(subRunes) <= len(runes); i++ {
				match := true
				for j := range subRunes {
					if runes[i+j] != subRunes[j] {
						match = false
						break
					}
				}
				if match {
					return &object.Integer{Value: int64(i)}
				}
			}
			return &object.Integer{Value: -1}
		},
	},

	// concat(...) 拼接多个字符串
	"concat": {
		Fn: func(args ...object.Object) object.Object {
			s, ok := args[0].(*object.String)
			if !ok {
				return newError("concat 的第一个参数必须是字符串")
			}
			var sb strings.Builder
			sb.WriteString(s.Value)
			for _, a := range args[1:] {
				switch v := a.(type) {
				case *object.String:
					sb.WriteString(v.Value)
				default:
					// 非字符串按 Inspect 转成文本，方便拼接
					sb.WriteString(v.Inspect())
				}
			}
			return &object.String{Value: sb.String()}
		},
	},

	// reverse() 反转字符串
	"reverse": {
		Fn: func(args ...object.Object) object.Object {
			s, ok := args[0].(*object.String)
			if !ok {
				return newError("reverse 的第一个参数必须是字符串")
			}
			runes := []rune(s.Value)
			for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
				runes[i], runes[j] = runes[j], runes[i]
			}
			return &object.String{Value: string(runes)}
		},
	},

	// join(sep) 把字符串的每个字符用 sep 连接（与数组 join 语义一致）
	"join": {
		Fn: func(args ...object.Object) object.Object {
			s, ok := args[0].(*object.String)
			if !ok {
				return newError("join 的第一个参数必须是字符串")
			}
			sep := ""
			if len(args) >= 2 {
				if v, ok := args[1].(*object.String); ok {
					sep = v.Value
				}
			}
			runes := []rune(s.Value)
			parts := make([]string, len(runes))
			for i, r := range runes {
				parts[i] = string(r)
			}
			return &object.String{Value: strings.Join(parts, sep)}
		},
	},
}

// arrayMethods 数组对象的方法
var arrayMethods = map[string]*object.Builtin{
	"length": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			return &object.Integer{Value: int64(len(a.Elements))}
		},
	},
	"push": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			for _, v := range args[1:] {
				a.Elements = append(a.Elements, v)
			}
			return a
		},
	},
	"pop": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			if len(a.Elements) == 0 {
				return NIL
			}
			a.Lock()
			last := a.Elements[len(a.Elements)-1]
			a.Elements = a.Elements[:len(a.Elements)-1]
			a.Unlock()
			return last
		},
	},
	"shift": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			if len(a.Elements) == 0 {
				return NIL
			}
			a.Lock()
			first := a.Elements[0]
			a.Elements = a.Elements[1:]
			a.Unlock()
			return first
		},
	},
	"unshift": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			a.Elements = append(args[1:], a.Elements...)
			return a
		},
	},
	"insert": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 3 {
				return newError("insert expects 2 arguments (index, value), got %d", len(args)-1)
			}
			a := args[0].(*object.Array)
			idx, ok := args[1].(*object.Integer)
			if !ok {
				return newError("insert index must be integer, got %s", args[1].Type())
			}
			i := idx.Value
			if i < 0 {
				i = 0
			}
			if i > int64(len(a.Elements)) {
				i = int64(len(a.Elements))
			}
			a.Elements = append(a.Elements, NIL)
			a.Lock()
			copy(a.Elements[i+1:], a.Elements[i:])
			a.Elements[i] = args[2]
			a.Unlock()
			return a
		},
	},
	"removeAt": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newError("removeAt expects 1 argument (index), got %d", len(args)-1)
			}
			a := args[0].(*object.Array)
			idx, ok := args[1].(*object.Integer)
			if !ok {
				return newError("removeAt index must be integer, got %s", args[1].Type())
			}
			i := idx.Value
			if i < 0 || i >= int64(len(a.Elements)) {
				return NIL
			}
			a.Lock()
			removed := a.Elements[i]
			a.Elements = append(a.Elements[:i], a.Elements[i+1:]...)
			a.Unlock()
			return removed
		},
	},
	"indexOf": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newError("indexOf expects 1 argument, got %d", len(args)-1)
			}
			a := args[0].(*object.Array)
			for i, e := range a.Elements {
				if objectsEqual(e, args[1]) {
					return &object.Integer{Value: int64(i)}
				}
			}
			return &object.Integer{Value: -1}
		},
	},
	"contains": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newError("contains expects 1 argument, got %d", len(args)-1)
			}
			a := args[0].(*object.Array)
			for _, e := range a.Elements {
				if objectsEqual(e, args[1]) {
					return TRUE
				}
			}
			return FALSE
		},
	},
	"slice": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			n := int64(len(a.Elements))
			var start, end int64 = 0, n
			if len(args) >= 2 {
				if s, ok := args[1].(*object.Integer); ok {
					start = s.Value
				}
			}
			if len(args) >= 3 {
				if e, ok := args[2].(*object.Integer); ok {
					end = e.Value
				}
			}
			if start < 0 {
				start = 0
			}
			if end > n {
				end = n
			}
			if start > end {
				start = end
			}
			a.RLock()
			elems := make([]object.Object, end-start)
			copy(elems, a.Elements[start:end])
			a.RUnlock()
			return &object.Array{Elements: elems}
		},
	},
	"concat": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			result := make([]object.Object, 0, len(a.Elements))
			result = append(result, a.Elements...)
			for _, other := range args[1:] {
				if oa, ok := other.(*object.Array); ok {
					result = append(result, oa.Elements...)
				} else {
					result = append(result, other)
				}
			}
			return &object.Array{Elements: result}
		},
	},
	"clear": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			a.Elements = []object.Object{}
			return a
		},
	},
	"join": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			sep := ""
			if len(args) >= 2 {
				if s, ok := args[1].(*object.String); ok {
					sep = s.Value
				}
			}
			parts := make([]string, 0, len(a.Elements))
			for _, e := range a.Elements {
				parts = append(parts, e.Inspect())
			}
			return &object.String{Value: strings.Join(parts, sep)}
		},
	},
	"reverse": {
		Fn: func(args ...object.Object) object.Object {
			a := args[0].(*object.Array)
			for i, j := 0, len(a.Elements)-1; i < j; i, j = i+1, j-1 {
				a.Lock()
				a.Elements[i], a.Elements[j] = a.Elements[j], a.Elements[i]
				a.Unlock()
			}
			return a
		},
	},
}

// hashMethods 哈希对象的方法
var hashMethods = map[string]*object.Builtin{
	"length": {
		Fn: func(args ...object.Object) object.Object {
			h := args[0].(*object.Hash)
			h.RLock()
			n := len(h.Pairs)
			h.RUnlock()
			return &object.Integer{Value: int64(n)}
		},
	},
	"keys": {
		Fn: func(args ...object.Object) object.Object {
			h := args[0].(*object.Hash)
			h.RLock()
			defer h.RUnlock()
			keys := make([]object.Object, 0, len(h.Pairs))
			for _, pair := range h.Pairs {
				keys = append(keys, pair.Key)
			}
			return &object.Array{Elements: keys}
		},
	},
	"values": {
		Fn: func(args ...object.Object) object.Object {
			h := args[0].(*object.Hash)
			h.RLock()
			defer h.RUnlock()
			values := make([]object.Object, 0, len(h.Pairs))
			for _, pair := range h.Pairs {
				values = append(values, pair.Value)
			}
			return &object.Array{Elements: values}
		},
	},
	"has": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newError("has expects 1 argument")
			}
			h := args[0].(*object.Hash)
			key, ok := args[1].(object.Hashable)
			if !ok {
				return newError("unusable as hash key: %s", args[1].Type())
			}
			h.RLock()
			_, exists := h.Pairs[key.HashKey()]
			h.RUnlock()
			return nativeBoolToBooleanObject(exists)
		},
	},
	// remove(key) 删除一个键，返回是否真的删掉了
	"remove": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newError("remove expects 1 argument")
			}
			h := args[0].(*object.Hash)
			key, ok := args[1].(object.Hashable)
			if !ok {
				return newError("unusable as hash key: %s", args[1].Type())
			}
			hk := key.HashKey()
			h.RLock()
			_, exists := h.Pairs[hk]
			h.RUnlock()
			if !exists {
				return nativeBoolToBooleanObject(false)
			}
			delete(h.Pairs, hk)
			return nativeBoolToBooleanObject(true)
		},
	},
	// get(key, default) 取键值，不存在时返回默认值（默认 nil）
	"get": {
		Fn: func(args ...object.Object) object.Object {
			if len(args) < 2 {
				return newError("get expects at least 1 argument")
			}
			h := args[0].(*object.Hash)
			key, ok := args[1].(object.Hashable)
			if !ok {
				return newError("unusable as hash key: %s", args[1].Type())
			}
			h.RLock()
			pair, ok := h.Pairs[key.HashKey()]
			h.RUnlock()
			if ok {
				return pair.Value
			}
			if len(args) > 2 {
				return args[2]
			}
			return NIL
		},
	},
}
