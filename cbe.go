package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"chronospp/cbackend"
	"chronospp/ir"
	"chronospp/lexer"
	"chronospp/parser"
)

const cbeUsage = `chpp cbe —— 编译为原生可执行文件
把 Chronospp 脚本直接编译为原生可执行文件。
优先使用已安装的 gcc/clang/cc（Windows 也会查找常见 MinGW 路径）；
找不到时 Windows 回退到内置 TinyCC（首次使用自动解压到 ~/.chronos/toolchains/）。
都不需要 Go 工具链。

用法：
  chpp cbe <file.chpp> [-o <输出文件>]
  chpp cbe <file.chpp> --emit-c <文件>     # 同时保留生成的 C 源码
  chpp cbe <file.chpp> --emit-c-only <文件> # 只生成 C 源码，不调用 C 编译器
  chpp cbe <file.chpp> --cc <编译器路径>     # 指定 C 编译器（tcc/gcc/clang，也可用 CHPP_CC）
  chpp cbe --help

当前支持：整数/浮点/字符串/布尔/nil、let/const、算术/比较/逻辑运算、
if/else、while、for x in range(...)/数组/字符串、break/continue、顶层函数与递归、return、export 语句、
局部命名函数（语句位置、自递归、闭包捕获、for 每轮绑定、catch/块内、遮蔽顶层函数）、
while/for ... else、复合赋值 += -= *= /= %=（变量/数组下标/字段）、
表达式位置自增/自减（后缀 x++ / x-- 返回旧值、前缀 ++x / --x 返回新值；目标限变量/数组下标/属性，
排除 super 属性；整条语句 x++ / x-- 仍保持原语句级糖，等价 x += 1 / x -= 1）、
赋值表达式（含复合赋值）返回新值；简单/复合赋值先求值 RHS，再求值目标对象/下标（各一次）、
match 表达式（按顺序惰性比较、default/无匹配返回 nil、嵌套、分支内 let/for/try/闭包/局部函数）、
语句位置 match 分支内 return/break/continue（作用于外层函数/循环，支持 try/finally 穿透）、
表达式位置 match 分支内 return/break/continue（产出 RETURN_VALUE/BREAK/CONTINUE 值对象，分支立即结束；
函数隐式返回边界解一层 ReturnValue，显式 return 不解包；分支内 try/finally/transaction 先执行 finally；
break/continue 目标为 match 内循环时仍正常控制流；嵌套函数体恢复普通 return）、
import（本地模块文件相对/绝对路径与 .chpp/.px/index 解析、每次 import 独立实例、嵌套导入、实时导出绑定、
循环 import 编译期检测；内置 math/json 的默认/别名绑定、属性/函数调用、type/str、参数转换与错误文案；
json.parse/stringify/pretty/valid、Go encoding/json 风格的键排序/缩进/转义/浮点格式与常见错误文案）、
import "fs"（read/write/append/exists/isDir/size/list/mkdir/remove/rename/join/base/dir/ext/abs；
成功语义与参数校验文案、列表排序、递归 mkdir/remove、UTF-8 文本内容）、
import "os"（readFile/writeFile/appendFile/readBinary/writeBinary/exists/remove/mkdir/listDir/join/abs/basename/
dirname/getenv/setenv/cwd/chdir；Inspect 参数转换、自动建父目录、字节数组、环境/工作目录；os.run/os.exec 进程执行：
直接执行/shell、stdout/stderr 与退出码、ENOENT 错误文案对齐）、
import "crypto"（md5/sha1/sha256/sha512 十六进制哈希、hmacSha256、base64Encode/Decode、hexEncode/Decode、
randomBytes；标准算法与 Go 结果一致、常见编解码错误文案对齐）、
import "stream" 启用 prints/cout << 输出链（endl/flush）与 inputs >> 按行读入（int/float/bool/默认字符串，
未标注变量按初值推断类型，错误文案对齐）；let 带初值类型标注 int/float/bool/string/any/array/dict 及初值转换/检查、
make 无初始值声明（int→0、float→0、string→""、bool→false、array→[]、dict→{}、any/无类型→nil）、
类型化变量的 =/复合赋值做隐式转换与类型检查（显式 let/make、标量初值推断的无标注 let、带类型标注参数；
失败报 type mismatch: declared T, got U，可 catch 且不改原值；数组/字典/nil/any 无约束）、
import "test"（test.run 校验参数后跳过、test.skip；独立运行不在测试收集器上下文）、
import "ui"（reset/title/text/button/input/checkbox/slider/select/list/progress/image/row/card/show/html；
元素 ID 与回调 ID 共用 Seq、元素方法 update/set/id、type UI_ELEMENT/Inspect、完整 HTML 渲染与错误文案对齐；回调只登记 ID）、
import "window"（open/openFile/openHtml/pickFolder/pickFile/create：启动平台 WebView 宿主并阻塞到关闭；open 传 URL、openFile 传本地 HTML 路径、
openHtml 写 UTF-8 临时文件后加载并清理；create 返回窗口句柄，提供 loadUrl/loadHtml/loadFile/setTitle/setSize/eval/onMessage/emit/onEvent/run/show/close/minimize/maximize/restore/hide，
默认 about:blank；setTitle/setSize 在 run() 前设置下次窗口参数、在 run()/show() 期间实时修改当前窗口；eval 在页面加载后执行 JS 并写 CHRONOS_WEBVIEW_EVAL_OUT（运行期间调用立即执行）；onMessage 接收 window.chronos.send 消息：宿主在 CHRONOS_WEBVIEW_MESSAGES_STDOUT=1 时写到 stdout，运行时边读边实时回调原始 JSON（窗口仍打开时即可执行；回调抛错终止宿主并传播）；emit 在 run()/show() 期间把 {"type":"chronos:event","name":...,"data":...} 追加到控制文件（CHRONOS_WEBVIEW_CONTROL_OUT），宿主定时轮询并 PostWebMessageAsJson，页面 window.chronos.on(name, callback) 接收 data；onEvent 在 CHRONOS_WEBVIEW_EVENTS_STDOUT=1 时实时接收宿主以 @chronos-event 前缀写到 stdout 的 load/close/resize/minimize/maximize/restore/hide/show/title 事件（回调收到前缀后的原始 JSON，回调抛错终止宿主并传播）；close/minimize/maximize/restore/hide 在运行期间通过控制文件发送 @chronos-host 命令、运行外调用报 window.<方法> 只能在 run()/show() 期间调用；show 与 run 等价（同样阻塞到窗口关闭）；pickFolder/pickFile 调用宿主原生文件夹/文件选择（取消返回 nil）；Windows/Linux 宿主 JS 桥提供 window.chronos.pickFolder() 与 window.chronos.pickFile() Promise；Linux 宿主为 nativeui/linux/bin/chronos-webview（GTK3 + WebKit2GTK 4.1）；Android 通过 nativeui/android/host 的 chronos-webview-android 包装器接入宿主 APK（CHRONOS_WEBVIEW_HOST 指向包装器，CHRONOS_WEBVIEW_ANDROID_AM/CHRONOS_WEBVIEW_ANDROID_DIR 可覆盖；设备端 WebView 渲染待验证）；
参数校验与宿主失败文案对齐；WASM 不可用）、
assert/assertEq/assertThrows 内置（失败抛可捕获运行时错误；严格类型相等；assertThrows 捕获 throw/运行时错误）、
数组字面量与下标读写、字符串下标（数组/字符串越界读/写报 index out of bounds: 下标 (length 长度)，负索引读支持）、数组/字符串切片、数组拼接、push/pop、
const 只读（赋值/复合赋值在运行时抛可 catch 的 cannot reassign to constant: X，检查先于类型转换；import 覆盖已有 const 绑定保留只读标记）、
字典字面量（let dict d = {} 造空字典）、字典下标读写、for k in 字典 遍历键、
字典 keys/values/has/remove/get/length 方法、
顶层函数引用、匿名函数 fn(...) {...}、闭包捕获（按引用捕获外层局部变量）、函数作为参数/返回值/数组或字典元素、
无类型顶层函数名统一为全局活绑定（声明执行前读取/调用/闭包提前调用运行期报可捕获的 identifier not found，
声明点在当前 cell 写入函数闭包后可用；可声明前/后赋值、覆盖为闭包/非函数、嵌套函数更新全局、经绑定递归、声明点重定义；
读取/调用用当前绑定，mark/restore 按变量 cell 单次快照；
带参数类型标注的顶层函数：同样有全局隐式活绑定 + 声明门控；声明先点亮门控，再仅在普通绑定未定义时写入函数值（不覆盖已有赋值/let）；
赋值只改普通绑定；顶层调用按实参类型查重载表（精确/可隐式转换/any）后回退普通绑定并第二次求值实参，函数/闭包/for/catch 子环境只走普通绑定；同名带参数类型标注顶层函数重载仍编译期拒绝；
try/catch/finally/throw（catch 绑定错误消息字符串，运行时错误可捕获；catch 环境独立、finally 总是执行）、
transaction { ... } 事务块（入口快照当前环境非 const 变量，throw/运行时错误时回滚并原样重抛；成功/return/
break/continue 不回滚；浅快照；嵌套逐层回滚；外层环境变量不回滚）、
未声明直接赋值隐式创建变量（当前运行时环境内创建；首次赋值前读取/复合赋值报运行时可 catch 的 identifier not found；
首次赋值不记历史、后续赋值记历史；闭包/for 每轮/catch 独立，if/while 共享；mark/restore 与 transaction 按 cell 的
defined 状态处理尚未赋值的隐式变量；普通内置函数名的隐式遮蔽已支持（赋值前读取/调用回退内置函数值，首次赋值后使用
  变量值，闭包共享同一 cell）；求值器特殊全局名中 mark/restore/diff/withSnapshot/Timeline 与 prints 的
  隐式赋值已支持（读取走同名变量，时间旅行 API 调用仍特殊拦截）；start/close/startTime/inputs 与全局高阶
  函数名 map/filter/forEach/reduce/find/sort 的隐式赋值已支持（HOF 调用在绑定未定义时回退特殊形式，首次赋值后调用绑定值）；无类型顶层函数名赋值已支持，带参数类型标注的
  顶层函数名赋值仍编译期拒绝）、
完全未声明的标识符读取/函数调用在当前语句运行时报 identifier not found（可 catch）、
变量历史与 traveller（每次成功赋值在当前 cell 记录旧值，上限 100 步，声明清空历史；普通变量 x.rollback()；
let/make traveller 声明后提供 current/value/history/changes/step 属性与 history()/at(n)/changes()/step()/reset() 方法，
rollback 空历史报 Traveller history is empty；.changes() 方法返回哈希数组、.changes 属性返回 [old,new] 数组；闭包共享 cell 历史）、
值快照 withSnapshot(targets, callback)（数组记长度、字典复制键值对；先快照再求值并调用 callback；回调抛错恢复后按原消息/行号重抛，回调表达式求值抛错不恢复；数组只截断不增长、字典全量恢复）与
Timeline(target)（type TIMELINE/str <timeline>/身份相等；commit 追加快照返回 nil，undo 弹出并恢复返回 target；数组只截断不增长、字典全量恢复；带参/未知方法/空栈错误文案对齐）、
环境时间点 mark([name])/restore(mark)/diff(mark)（MARK 类型/<mark NAME>/身份相等；mark 只求值首个名称实参并快照当前环境非 const 变量与顶层函数，无参名 t<序号>；
restore/diff 参数个数或类型错误文案对齐且个数错误不求值实参；restore 写回匹配 cell 不改历史并返回计数（含顶层函数），diff 返回变化/新增变量与函数名数组；
限制：仅同一运行时环境、不含 const、默认无参名文本与解释器不同）、
class 声明与实例（属性/方法/this/new/类调用、方法绑定、类成员访问、局部类及闭包捕获 this）、
类方法/闭包漏写 this. 的未知标识符提示（thisMemberHint 对齐解释器：按实例实际类的自身字段/方法提示
identifier not found: X（类 C 的字段，这里要写 this.X）或 …的方法，这里要写 this.X()）；非成员仍报通用错误）、
函数调用求值顺序（未知/未解析 callee 先报标识符错误或成员提示再求值实参；普通非函数变量调用先求值实参再报 not a function）、
继承 extends 与 super（父类链方法/init 查找、super 方法/属性、super 属性赋值更新直接父类默认属性（支持复合赋值与赋值表达式，不修改实例自身字段）、多级继承、嵌套闭包中的 super）、
interface 声明、extends 单/多父接口继承（支持单父和多父接口：父接口从左到右按普通标识符求值，
方法合并各父接口按顺序在前、自身在后；缺失父接口运行期 identifier not found，非接口父级 interface parent must be an interface, got T）与 implements 校验
（类声明时校验接口存在/类型/方法名，局部接口与接口对象类型）、
函数/闭包/方法参数与返回类型标注（int/float/string/bool/array/dict/any/void、隐式转换/严格检查、
绑定方法与 init 的转换语义与解释器一致；泛型函数类型参数忽略；C 风格返回类型函数）、
泛型类（class Box<T>、new Box<int>(...) 特化、类型实参校验、方法类型替换、init 参数推断字段约束、
泛型继承/super、实例类型名；直接类调用不特化与解释器一致）、
字符串/数组内置方法（length/upper/lower/trim/contains/split/replace/slice/indexOf/concat/reverse/join，
数组 push/pop/shift/unshift/insert/removeAt/clear，以及数组高阶方法 map/filter/forEach/find/reduce）、
print/println/str/string/int/float/bool/type/len/abs/min/max/push/pop/shift/unshift/keys/values/unique/flatten/
zip/enumerate/sum/product/floor/ceil/round/sqrt/pow/random/sleep/now/elapsed/input/inputInt/inputFloat/range/
assert/assertEq/assertThrows；
集合函数语义/错误文案对齐解释器（keys/values 顺序为插入序）；数学/时间函数返回类型与错误文案对齐解释器；
input([prompt])/inputInt/inputFloat 读一行并打印提示（提示取第一个参数 Inspect；EOF 为空串；解析失败错误可 catch）；
range([start,] end[, step]) 返回惰性 RANGE 对象（type RANGE、len/for/str/打印；step 非 0；不可下标/方法；元素 >1000 打印 <range: N items>）；
内置函数值（let f = print/len/...；type BUILTIN、str builtin function、同一内置名单例相等、可作为参数/返回值/数组元素/
高阶方法回调，调用时参数个数/类型错误为可捕获运行时错误）；min/max 支持数组参数。
全局形式数组高阶函数 map/filter/forEach/find/reduce(arr, fn...) 与 sort(arr[, fn])（稳定排序返回新数组；
无同名用户函数/绑定时生效；参数/回调/比较器错误可捕获且文案对齐解释器）；min/max 支持数字字符串比较。
now/elapsed 在三端均为亚秒精度（Windows 用 GetSystemTimeAsFileTime 100ns 换算 Unix 秒，Linux/macOS 用 clock_gettime）；
sleep 在 Windows 上用 Sleep 挂起整毫秒 + QPC 忙等不足 1ms 余数（POSIX 用 nanosleep）；random 序列与解释器不同。
函数/方法/init/闭包/局部命名函数 else 分支（函数体执行完——含提前 return/抛错——后运行，共享环境可读参数/局部/this；
else 的返回值/控制流/错误被忽略，函数返回值仍为函数体结果）、
指针（&变量名 取地址、*p 读取、*p = v / 复合赋值；指针持有变量 cell，写入经 const/类型转换校验与历史栈；
type 为 POINTER、str/打印 <pointer to X>、按指针身份相等、不可作哈希键；支持逃逸局部变量、闭包捕获、嵌套指针、
函数名指针读取/重新赋值；函数参数指针标注 int *p 接受，运行时不做指针类型检查；未定义取地址与非指针读/写错误文案对齐；
限制：指针指向 traveller 的历史细节与未执行 if/while 分支中局部变量按静态 cell 视为已定义）、
同名带参数类型标注命名函数重载（顶层/嵌套/函数/闭包/方法/for 循环体/catch 环境独立重载表；精确 >
可隐式转换 > any > 普通绑定回退；回退时实参第二次求值；支持 C 风格函数与表达式位置 typed 命名函数）、
大数（超出 int64 的整数字面量；big int/big big int/long/long long 与
big float/long double 类型标注、隐式转换与零值；BigInt 任意精度十进制整数、BigFloat 256 位二进制浮点；
+ - * / % == != < <= > >= 与 int/float 混合、str/print/type/bool；格式化与错误文案对齐解释器；
无独立 big float 字面量，一元 - 按解释器报 unknown operator）、
ffi 模块（load/ptr/str/deref/alloc；FFI_LIB/FFI_PTR 类型与 Inspect；lib.call 整数 ABI Windows 最多 8 参、POSIX 最多 16 参、
字符串参数保活、符号/参数/声明/方法错误文案；lib.declare/symbols；Windows 浮点调用报注册失败，
Linux/macOS 单/双浮点参数直接调用）、
process 模块（find/list/maps/readBytes/writeBytes/readInt/writeInt/readFloat/writeFloat/scanInt；
Windows 用 Toolhelp32/OpenProcess/ReadProcessMemory/WriteProcessMemory/VirtualQueryEx，Linux 读 /proc 并
经 /proc/pid/mem 回退 process_vm_readv/writev；参数校验与错误文案对齐）、
requests 模块（get/post/put/delete/head/getJson/download/quote；响应哈希 status/ok/text/url/headers，
默认 UA Chronospp/1.0，哈希 body 转 JSON 并带 Content-Type，下载写文件；Windows 用 WinHTTP 支持 HTTP/HTTPS，
Linux/macOS 用 POSIX socket 支持 HTTP（HTTPS 报错））、
server 模块（get/post/put/delete/route/getx/postx/putx/deletex 路由注册与覆盖规则、:param 匹配、routes()、
listen(port)、serve(port, staticDir) 静态文件（index.html、目录 301 重定向、目录列表、常见 MIME、/index.html 重定向；
Accept-Ranges/Last-Modified、HEAD 无响应体、If-Modified-Since 304、单段/多段 Range 与 If-Range）；
请求上下文 method/path/query/headers/params/body；响应 nil/错误/哈希/其它值的状态、Content-Type 与 JSON 序列化；
请求串行处理；handler 错误 500 带 ERROR 行号与调用栈）、
start()/close()/startTime() 任务（Windows CreateThread / POSIX pthread 并行执行；全局 GIL 串行化脚本执行，
while/for 每 1000 轮与 sleep 让出；任务独立输出缓冲按任务顺序整段刷出；每任务 else、start(...) else、
prints(...) 任务内无换行；close(fn) 取消运行中任务，循环退出并返回 partial 结果；startTime() 总/分任务耗时；
任务错误为 ERROR 值对象：type 为 ERROR、str/数组 Inspect 带出错行号与任务创建/调用栈帧，
下标取出/let/type/print/str/len/调用实参时传播，try/catch 捕获消息字符串，迭代变量未使用不传播；
嵌套 start 顺序内联执行）、
所有内置模块（math/json/fs/os/crypto/stream/test/ui/ffi/process/requests/server/window）与本地模块文件、
~/.chronos/packages 第三方包均已支持（隐式创建变量、普通内置函数名的隐式遮蔽、mark/restore/diff/withSnapshot/
Timeline 与 prints、start/close/startTime/inputs 与全局数组高阶函数名的隐式赋值已支持；同名带参数类型标注的顶层/嵌套函数重载已支持，单个带类型函数名赋值已支持）；
限制：upper/lower 按 Go unicode.ToUpper/ToLower 简单映射覆盖全部 Unicode 码点；其余字符串操作按 UTF-8 rune；
字典无固定遍历顺序（解释器 Go map 顺序本就不确定，C 后端为插入顺序）；
局部命名函数前向引用与互递归（同环境语句位置局部命名函数在作用域入口预声明为未定义隐式 cell，先创建的闭包捕获该 cell，声明执行前读取/调用报可捕获 identifier not found，声明执行后可用；含嵌套 if/while/try/match/transaction、函数体与 else、模块顶层；let/const 与表达式位置命名函数不预声明）；
闭包与局部命名函数只能捕获其声明之前已声明的外层局部 let/const 变量（let/const 声明前向可见性仍为限制）；
表达式位置命名函数（let f = fn g... / 调用实参）求值时定义并返回闭包，覆盖已有变量时清除类型约束；
表达式位置 class/interface（let x = class C {...} / return interface I {...} 等）求值时定义名字
（覆盖绑定清类型约束）并返回类/接口对象，属性/接口先于新名字绑定求值；
同一作用域重复声明类/接口/局部命名函数/let/const 复用同一绑定（重声明清空历史；const 标记粘性保留；旧闭包/实例保留原语义）；
异常输出带调用栈帧（运行时错误带行号，显式 throw 不带行号但带栈帧，未捕获退出码 1）；
transaction 回滚只恢复当前环境可见变量的绑定（浅快照，不撤销数组/对象内容变更），外层环境不回滚；
变量声明在未执行 if/while 分支中时，C 后端静态 cell 仍会把该变量列入快照（解释器此时环境中没有该变量）；
match 分支使用外层环境：分支声明的变量对后续分支/匹配之后可见（同 if 的静态解析限制），重复声明编译期拒绝；
语句位置 match 内联生成，分支内 return/break/continue 作用于外层函数/循环（含 try/finally 穿透）；
表达式位置 match 分支内 return/break/continue 产出 RETURN_VALUE/BREAK/CONTINUE 值对象（GNU 语句表达式唯一标签 +
goto，分支内 try/finally/transaction 以 flow 4/5/6 穿透 finally；函数隐式返回边界解一层 ReturnValue，显式 return
不解包；嵌套函数体重置 match 上下文；顶层 match 逃逸同样产出值对象）；
本地模块优先于内置模块（相对路径基于导入文件目录；绝对路径、省略扩展名、index 文件按解释器规则解析）；
每次 import 执行创建独立模块实例（独立 env/闭包/状态）；循环 import 编译期拒绝；
模块顶层函数按语句顺序作为局部闭包处理（自递归/闭包捕获/前向引用与互递归支持）；模块顶层 return 编译期拒绝；
export 关键字不筛选模块导出，模块根环境的全部绑定可访问；第三方包解析已支持；内置模块已全部支持；
math.random/randInt 用 C rand 实现（与 Go 随机序列不同，只保证取值范围）；数学函数错误文案与解释器一致；
json 基于 Go encoding/json 语义：数字先按 float64 解析再转整数值、stringify/pretty 键按字节排序、HTML 字符与
U+2028/U+2029 转义、非 JSON 值序列化为 null、NaN/Inf 报错文案对齐；极端深层嵌套/非法 UTF-8 与部分畸形 JSON
的错误细节可能不同；json 解析递归深度受 C 栈限制；
fs 路径规则按 Windows/POSIX 平台分隔符对齐 Go filepath（join/base/dir/ext/abs），文件操作错误统一带
Go 风格前缀（fs.X 失败: op path），但具体 OS 错误文案与 Go 可能不同；Windows 非 ASCII 路径受窄字符 C API 限制，
符号链接/权限/rename 覆盖已存在目标等边界可能与 Go 不一致；
os 参数按 Inspect 转字符串（数字/布尔等也可作路径或内容），writeFile/appendFile/writeBinary 自动建父目录，
writeBinary 字节按低 8 位回绕，readBinary 返回 0-255 整数数组；错误前缀 os.X: 对齐但 OS 文本可能不同；
os.run/os.exec 已支持（直接执行/经 shell、返回 {code,out,err} 或 stdout/stderr 字符串，缺参/ENOENT 文案对齐）；环境变量/工作目录修改只影响当前进程；
crypto 哈希/HMAC/base64/hex 为纯 C 标准算法实现；base64 解码忽略 CR/LF、常见非法输入报错位置对齐；
randomBytes 在 POSIX 读 /dev/urandom，Windows 优先动态加载 bcrypt.dll 调 BCryptGenRandom，失败才回退时间种子 rand()；
stream 检测运行时名为 stream 的 MODULE 变量（别名导入不算，未导入/错左操作数是可被 catch 的运行时错误）；
inputs >> 仅读取类型明确（显式标注或未标注初值推断）已声明变量；未导入/类型缺失/未声明在读取前报错，
int/float 解析失败会先消费该行再报错；函数体顶层作用域导入顺序限制同静态解析；
test 模块只实现独立运行语义（test.run 校验参数但不执行、test.skip 直接返回 nil），不接入 chpp test 用例收集/
报告；assert/assertEq/assertThrows 失败时抛运行时错误（可 catch），参数个数错误也为运行时错误；
assertEq 用严格类型比较（int 1 与 float 1.0 不相等）；assertThrows 只接受普通函数（非绑定方法/内置）；
struct 与 class 同等支持（字段由解析器按类型置零值；struct 可含方法/泛型/重声明）；类名同作用域重复声明会覆盖绑定（旧实例保留旧类）；this/super 在方法外是运行期可捕获错误；
泛型类由 new 特化（直接类调用不特化，与解释器一致），无泛型接口/泛型方法独立类型参数/类型别名；
接口仅在类声明时按方法名校验（不校验参数签名、无运行时接口类型/鸭子类型）；接口重复声明覆盖绑定；
父类字段默认值不复制到子类实例，super.property 只读直接父类默认属性（与解释器一致）。
不支持的构造会在编译期报错并带行号，不会静默降级。

选项:
  -o, --output <文件>   输出可执行文件名（默认取脚本名）
  --emit-c <文件>       同时写出生成的 C 源码（大数支持文件 chpp_libbf/cutils/big_support 也写到旁边）
  --emit-c-only <文件>  只生成 C 源码，不编译（同时写出大数支持文件）
  --cc <路径>           指定 C 编译器（默认内置 TinyCC / 系统编译器）
  --target, -t <os> [架构]  目标平台；CBE 仅支持当前宿主目标（如 windows/amd64），
                        跨目标请使用 chpp aot（内置 TinyCC 不能交叉编译）
  -h, --help            显示这段帮助
`

const cbeUsageEn = `Usage: chpp cbe <file.chpp> [-o output] [--emit-c file] [--emit-c-only file] [--cc path] [--target <os> [arch]]

Compile a Chronospp script into a native executable.

Options:
  -o, --output <file>       Output executable path (default: script name)
  --emit-c <file>           Also write the generated source
  --emit-c-only <file>      Only generate source, do not compile
  --cc <path>               Use a specific C compiler
  --target, -t <os> [arch]  Target platform; only the current host target is supported
                            (e.g. windows/amd64). For cross-target builds use: chpp aot
  -h, --help                Show this help
`

func cmdCBE(args []string, stdout, stderr io.Writer) int {
	var srcPath, outPath, emitCPath, ccFlag string
	var targetOS, targetArch string
	emitOnly := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-o" || a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: -o requires an output file name")
				return 2
			}
			i++
			outPath = args[i]
		case strings.HasPrefix(a, "-o="):
			outPath = strings.TrimPrefix(a, "-o=")
		case strings.HasPrefix(a, "--output="):
			outPath = strings.TrimPrefix(a, "--output=")
		case a == "--emit-c":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --emit-c requires a file path")
				return 2
			}
			i++
			emitCPath = args[i]
		case strings.HasPrefix(a, "--emit-c="):
			emitCPath = strings.TrimPrefix(a, "--emit-c=")
		case a == "--emit-c-only":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --emit-c-only requires a file path")
				return 2
			}
			i++
			emitCPath = args[i]
			emitOnly = true
		case strings.HasPrefix(a, "--emit-c-only="):
			emitCPath = strings.TrimPrefix(a, "--emit-c-only=")
			emitOnly = true
		case a == "--cc":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --cc requires a C compiler path")
				return 2
			}
			i++
			ccFlag = args[i]
		case strings.HasPrefix(a, "--cc="):
			ccFlag = strings.TrimPrefix(a, "--cc=")
		case a == "--target" || a == "-t":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --target requires a platform (e.g. linux / windows / darwin)")
				return 2
			}
			i++
			osName, arch, next, ok := targetFromFlagValue(args[i], args, i, stderr)
			if !ok {
				return 2
			}
			targetOS, targetArch, i = osName, arch, next
		case strings.HasPrefix(a, "--target=") || strings.HasPrefix(a, "-t="):
			val := a[strings.Index(a, "=")+1:]
			osName, arch, next, ok := targetFromFlagValue(val, args, i, stderr)
			if !ok {
				return 2
			}
			targetOS, targetArch, i = osName, arch, next
		case a == "-h" || a == "--help":
			if Lang == "zh" {
				fmt.Fprint(stdout, cbeUsage)
			} else {
				fmt.Fprint(stdout, cbeUsageEn)
			}
			return 0
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "error: unknown option %s\n", a)
			return 2
		default:
			if srcPath != "" {
				fmt.Fprintln(stderr, "error: only one input file is allowed")
				return 2
			}
			srcPath = a
		}
	}
	if srcPath == "" {
		fmt.Fprintln(stderr, "error: missing input file (usage: chpp cbe <file.chpp> [-o output] [--emit-c file])")
		return 2
	}
	targetOS, targetArch, terr := resolveBuildTarget(targetOS, targetArch)
	if terr != nil {
		fmt.Fprintf(stderr, "error: invalid target: %v\n", terr)
		return 2
	}
	if targetOS != runtime.GOOS || targetArch != runtime.GOARCH {
		fmt.Fprintf(stderr, "error: this compiler only supports the current host target %s/%s; --target %s/%s is not supported (use 'chpp aot' for cross-target builds)\n",
			runtime.GOOS, runtime.GOARCH, targetOS, targetArch)
		return 2
	}

	src, err := os.ReadFile(srcPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: failed to read %s: %v\n", srcPath, err)
		return 1
	}
	l := lexer.New(string(src))
	p := parser.New(l)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(stderr, "Syntax error: %s\n", e)
		}
		fmt.Fprintf(stderr, "error: %s has %d syntax error(s); aborting\n", srcPath, len(errs))
		return 1
	}
	baseDir := ""
	if absSrc, aerr := filepath.Abs(srcPath); aerr == nil {
		baseDir = filepath.Dir(absSrc)
	}
	irProg, err := ir.LowerWithBase(prog, baseDir)
	if err != nil {
		fmt.Fprintf(stderr, "Compilation failed: %v\n", err)
		return 1
	}
	cSrc, err := cbackend.Generate(irProg)
	if err != nil {
		fmt.Fprintf(stderr, "Code generation failed: %v\n", err)
		return 1
	}
	if emitCPath != "" {
		if err := os.WriteFile(emitCPath, []byte(cSrc), 0o644); err != nil {
			fmt.Fprintf(stderr, "error: failed to write generated source: %v\n", err)
			return 1
		}
		if err := cbackend.WriteBigSupportFiles(filepath.Dir(emitCPath)); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
	}
	if emitOnly {
		fmt.Fprintf(stdout, "✓ Code generated: %s\n", emitCPath)
		return 0
	}

	if outPath == "" {
		base := filepath.Base(srcPath)
		base = strings.TrimSuffix(base, filepath.Ext(base))
		if base == "" {
			base = "a.out"
		}
		if targetOS == "windows" && !strings.HasSuffix(strings.ToLower(base), ".exe") {
			base += ".exe"
		}
		outPath = base
	}
	cc, err := cbackend.FindCompiler(ccFlag)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if err := cbackend.Compile(cSrc, outPath, cc); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	var size int64
	if st, err := os.Stat(outPath); err == nil {
		size = st.Size()
	}
	fmt.Fprintf(stdout, "✓ Compilation complete: %s (%d bytes, target %s/%s)\n", outPath, size, targetOS, targetArch)
	fmt.Fprintln(stdout, "  Native executable; no chpp runtime or Go toolchain required.")
	return 0
}
