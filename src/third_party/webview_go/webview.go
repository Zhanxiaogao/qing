package webview

/*
#cgo CFLAGS: -I${SRCDIR}/libs/webview/include
#cgo CXXFLAGS: -I${SRCDIR}/libs/webview/include -DWEBVIEW_STATIC

#cgo linux openbsd freebsd netbsd CXXFLAGS: -DWEBVIEW_GTK -std=c++11
#cgo linux openbsd freebsd netbsd LDFLAGS: -ldl
#cgo linux openbsd freebsd netbsd pkg-config: gtk+-3.0 webkit2gtk-4.0

#cgo darwin CXXFLAGS: -DWEBVIEW_COCOA -std=c++11
#cgo darwin LDFLAGS: -framework WebKit -ldl

#cgo windows CXXFLAGS: -DWEBVIEW_EDGE -std=c++14 -I${SRCDIR}/libs/mswebview2/include
#cgo windows LDFLAGS: -static -ladvapi32 -lole32 -lshell32 -lshlwapi -luser32 -lversion

#include "webview.h"

#include <stdlib.h>
#include <stdint.h>

void CgoWebViewDispatch(webview_t w, uintptr_t arg);
void *CgoWebViewBind(webview_t w, const char *name, uintptr_t index);
void CgoWebViewUnbind(webview_t w, const char *name);

// qing 补丁：原生窗口创建回调 → Go（见 SetWindowCreatedHandler）。
extern void goWindowCreated(uintptr_t hwnd);
static void qingWindowCreatedTrampoline(void *hwnd, void *ud) {
  (void)ud;
  goWindowCreated((uintptr_t)hwnd);
}
static void qing_install_window_created_handler(void) {
  webview_set_window_created_handler(qingWindowCreatedTrampoline, NULL);
}
*/
import "C"
import (
	"encoding/json"
	"errors"
	_ "github.com/webview/webview_go/libs/mswebview2"
	_ "github.com/webview/webview_go/libs/mswebview2/include"
	_ "github.com/webview/webview_go/libs/webview"
	_ "github.com/webview/webview_go/libs/webview/include"
	"reflect"
	"runtime"
	"sync"
	"unsafe"
)

func init() {
	// Ensure that main.main is called from the main thread
	runtime.LockOSThread()
}

// Hints are used to configure window sizing and resizing
type Hint int

const (
	// Width and height are default size
	HintNone = C.WEBVIEW_HINT_NONE

	// Window size can not be changed by a user
	HintFixed = C.WEBVIEW_HINT_FIXED

	// Width and height are minimum bounds
	HintMin = C.WEBVIEW_HINT_MIN

	// Width and height are maximum bounds
	HintMax = C.WEBVIEW_HINT_MAX
)

type WebView interface {

	// Run runs the main loop until it's terminated. After this function exits -
	// you must destroy the webview.
	Run()

	// Terminate stops the main loop. It is safe to call this function from
	// a background thread.
	Terminate()

	// Show makes the native window visible. Must be called from the UI thread.
	//
	// qing 补丁（非上游 API）：配合环境变量 QING_WEBVIEW_DEFER_SHOW=1 使用 ——
	// 该变量置位时，窗口创建后不会自动显示，需要宿主主动调用本方法显示。
	Show()

	// SetVisible / TrySuspend / Resume 控制底层 WebView2 可见性与挂起/恢复（qing 补丁）。
	SetVisible(visible bool)
	TrySuspend()
	Resume()

	// Dispatch posts a function to be executed on the main thread. You normally
	// do not need to call this function, unless you want to tweak the native
	// window.
	Dispatch(f func())

	// Destroy destroys a webview and closes the native window.
	Destroy()

	// Window returns a native window handle pointer. When using GTK backend the
	// pointer is GtkWindow pointer, when using Cocoa backend the pointer is
	// NSWindow pointer, when using Win32 backend the pointer is HWND pointer.
	Window() unsafe.Pointer

	// SetTitle updates the title of the native window. Must be called from the UI
	// thread.
	SetTitle(title string)

	// SetSize updates native window size. See Hint constants.
	SetSize(w int, h int, hint Hint)

	// Navigate navigates webview to the given URL. URL may be a properly encoded data.
	// URI. Examples:
	// w.Navigate("https://github.com/webview/webview")
	// w.Navigate("data:text/html,%3Ch1%3EHello%3C%2Fh1%3E")
	// w.Navigate("data:text/html;base64,PGgxPkhlbGxvPC9oMT4=")
	Navigate(url string)

	// SetHtml sets the webview HTML directly.
	// Example: w.SetHtml(w, "<h1>Hello</h1>");
	SetHtml(html string)

	// Init injects JavaScript code at the initialization of the new page. Every
	// time the webview will open a the new page - this initialization code will
	// be executed. It is guaranteed that code is executed before window.onload.
	Init(js string)

	// Eval evaluates arbitrary JavaScript code. Evaluation happens asynchronously,
	// also the result of the expression is ignored. Use RPC bindings if you want
	// to receive notifications about the results of the evaluation.
	Eval(js string)

	// Bind binds a callback function so that it will appear under the given name
	// as a global JavaScript function. Internally it uses webview_init().
	// Callback receives a request string and a user-provided argument pointer.
	// Request string is a JSON array of all the arguments passed to the
	// JavaScript function.
	//
	// f must be a function
	// f must return either value and error or just error
	Bind(name string, f interface{}) error

	// Removes a callback that was previously set by Bind.
	Unbind(name string) error
}

type bindingEntry struct {
	index uintptr
	ctx   unsafe.Pointer
}

type webview struct {
	w         C.webview_t
	mu        sync.Mutex
	destroyed bool
	bound     map[string]bindingEntry
}

var (
	m        sync.Mutex
	index    uintptr
	dispatch = map[uintptr]func(){}
	bindings = map[uintptr]func(id, req string) (interface{}, error){}
)

// BindingCount 返回当前仍注册在全局表中的 Bind 回调数量（只读诊断用）。
func BindingCount() int {
	m.Lock()
	defer m.Unlock()
	return len(bindings)
}

func boolToInt(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// AutofillState 返回 Windows 后端「禁用 WebView2 自动填充」的执行结果位掩码。
//
// 这是 qing 对 third_party/webview_go 的补丁（见 libs/webview/include/webview.h
// 的 win32_edge_engine::disable_autofill 与 qing_autofill_state）：
// 窗口创建时会尝试关闭常规自动填充（Edge「保存的信息」下拉的来源）与密码回填。
//
// 返回值语义：
//
//	-1 = 尚未尝试（非 Windows 后端，或窗口还没创建）
//	 0 = 已尝试但取不到接口 / 设置失败（老 WebView2 运行时，优雅降级）
//	 bit0(1) = 常规自动填充已关闭
//	 bit1(2) = 密码自动保存 / 回填已关闭
//
// 仅供宿主把结果写进启动日志（壳层是 windowsgui 无控制台，log 会被丢弃），
// 不参与任何控制流：读失败也只是少一行日志。
func AutofillState() int { return int(C.webview_autofill_state()) }

// BrowserTracesState 返回「抹掉 WebView2 浏览器痕迹」的**回读**结果位掩码。
//
// 这是 qing 对 third_party/webview_go 的补丁（见 libs/webview/include/webview.h
// 的 strip_browser_traces / recheck_browser_traces 与 qing_browser_traces_state）。
//
// 与 AutofillState 的区别：那个记「put 调用成功」，本函数记**回读确认的实际值**
// —— 因为官方文档说 NavigationStarting 之后的设置要到下次顶层导航才生效，
// put 返回 S_OK 并不等于值真的是 FALSE。
//
// 返回值语义：
//
//	-1 = 尚未尝试（非 Windows 后端，或窗口还没创建）
//	 0 = 已尝试但一项都没回读确认（多半是老运行时缺 Settings3）
//	 bit0(1) = 右键菜单回读确认已关
//	 bit1(2) = 内置错误页回读确认已关
//	 bit2(4) = 浏览器快捷键回读确认已关
//	 bit3(8)  = 缩放控件回读确认已关（2026-11-19 起）
//	 bit4(16) = 双指缩放回读确认已关
//	 bit5(32) = 滑动导航回读确认已关
//
// 仅供宿主写进启动日志，不参与任何控制流。
func BrowserTracesState() int { return int(C.webview_browser_traces_state()) }

// New calls NewWindow to create a new window and a new webview instance. If debug
// is non-zero - developer tools will be enabled (if the platform supports them).
func New(debug bool) WebView { return NewWindow(debug, nil) }

// NewWindow creates a new webview instance. If debug is non-zero - developer
// tools will be enabled (if the platform supports them). Window parameter can be
// a pointer to the native window handle. If it's non-null - then child WebView is
// embedded into the given parent window. Otherwise a new window is created.
// Depending on the platform, a GtkWindow, NSWindow or HWND pointer can be passed
// here.
func NewWindow(debug bool, window unsafe.Pointer) WebView {
	// qing 补丁：窗口在 webview_create 内部创建，回调必须在它之前装好。
	if windowCreatedHandler != nil {
		C.qing_install_window_created_handler()
	}
	w := &webview{bound: make(map[string]bindingEntry)}
	w.w = C.webview_create(boolToInt(debug), window)
	return w
}

// windowCreatedHandler 只在进程启动时设置一次（主窗口），回调后自动清除。
var windowCreatedHandler func(hwnd uintptr)

// SetWindowCreatedHandler 注册「原生窗口刚创建、WebView2 尚未初始化」时的一次性回调
// （qing 补丁）。必须在第一次 New/NewWindow 之前调用。
//
// 回调里可以摆几何、显示窗口、创建自绘子窗口：随后 webview_create 会同步泵消息
// 直到 WebView2 就绪，这期间子窗口的 WM_PAINT/WM_TIMER 都能正常派发。
func SetWindowCreatedHandler(f func(hwnd uintptr)) {
	windowCreatedHandler = f
}

//export goWindowCreated
func goWindowCreated(hwnd C.uintptr_t) {
	// 一次性：先取走再清空。若不清空，之后每个子窗口（设置/断点/详情/AI…）
	// 走 NewWindow 时都会重新装钩子，把子窗口当成主窗口画启动画面。
	f := windowCreatedHandler
	windowCreatedHandler = nil
	if f != nil {
		f(uintptr(hwnd))
	}
}

func (w *webview) Destroy() {
	w.mu.Lock()
	if w.destroyed {
		w.mu.Unlock()
		return
	}
	w.destroyed = true
	bound := w.bound
	w.bound = nil
	wPtr := w.w
	w.w = nil
	w.mu.Unlock()

	if wPtr != nil {
		C.webview_destroy(wPtr)
	}
	if len(bound) > 0 {
		m.Lock()
		for _, ent := range bound {
			delete(bindings, ent.index)
			if ent.ctx != nil {
				C.free(ent.ctx)
			}
		}
		m.Unlock()
	}
}

func (w *webview) Run() {
	C.webview_run(w.w)
}

func (w *webview) Terminate() {
	C.webview_terminate(w.w)
}

// Show 显示被 QING_WEBVIEW_DEFER_SHOW 延迟显示的窗口（qing 补丁，见接口注释）。
func (w *webview) Show() {
	C.webview_show(w.w)
}

func (w *webview) SetVisible(visible bool) {
	if w.w == nil {
		return
	}
	v := C.int(0)
	if visible {
		v = 1
	}
	C.webview_set_visible(w.w, v)
}

func (w *webview) TrySuspend() {
	if w.w == nil {
		return
	}
	C.webview_try_suspend(w.w)
}

func (w *webview) Resume() {
	if w.w == nil {
		return
	}
	C.webview_resume(w.w)
}

func (w *webview) Window() unsafe.Pointer {
	return C.webview_get_window(w.w)
}

func (w *webview) Navigate(url string) {
	s := C.CString(url)
	defer C.free(unsafe.Pointer(s))
	C.webview_navigate(w.w, s)
}

func (w *webview) SetHtml(html string) {
	s := C.CString(html)
	defer C.free(unsafe.Pointer(s))
	C.webview_set_html(w.w, s)
}

func (w *webview) SetTitle(title string) {
	s := C.CString(title)
	defer C.free(unsafe.Pointer(s))
	C.webview_set_title(w.w, s)
}

func (w *webview) SetSize(width int, height int, hint Hint) {
	C.webview_set_size(w.w, C.int(width), C.int(height), C.webview_hint_t(hint))
}

func (w *webview) Init(js string) {
	s := C.CString(js)
	defer C.free(unsafe.Pointer(s))
	C.webview_init(w.w, s)
}

func (w *webview) Eval(js string) {
	s := C.CString(js)
	defer C.free(unsafe.Pointer(s))
	C.webview_eval(w.w, s)
}

func (w *webview) Dispatch(f func()) {
	m.Lock()
	for ; dispatch[index] != nil; index++ {
	}
	dispatch[index] = f
	m.Unlock()
	C.CgoWebViewDispatch(w.w, C.uintptr_t(index))
}

//export _webviewDispatchGoCallback
func _webviewDispatchGoCallback(index unsafe.Pointer) {
	m.Lock()
	f := dispatch[uintptr(index)]
	delete(dispatch, uintptr(index))
	m.Unlock()
	f()
}

//export _webviewBindingGoCallback
func _webviewBindingGoCallback(w C.webview_t, id *C.char, req *C.char, index uintptr) {
	m.Lock()
	f := bindings[uintptr(index)]
	m.Unlock()
	if f == nil {
		s := C.CString(`"binding released"`)
		defer C.free(unsafe.Pointer(s))
		C.webview_return(w, id, -1, s)
		return
	}
	jsString := func(v interface{}) string { b, _ := json.Marshal(v); return string(b) }
	status, result := 0, ""
	if res, err := f(C.GoString(id), C.GoString(req)); err != nil {
		status = -1
		result = jsString(err.Error())
	} else if b, err := json.Marshal(res); err != nil {
		status = -1
		result = jsString(err.Error())
	} else {
		status = 0
		result = string(b)
	}
	s := C.CString(result)
	defer C.free(unsafe.Pointer(s))
	C.webview_return(w, id, C.int(status), s)
}

func (w *webview) Bind(name string, f interface{}) error {
	v := reflect.ValueOf(f)
	// f must be a function
	if v.Kind() != reflect.Func {
		return errors.New("only functions can be bound")
	}
	// f must return either value and error or just error
	if n := v.Type().NumOut(); n > 2 {
		return errors.New("function may only return a value or a value+error")
	}

	binding := func(id, req string) (interface{}, error) {
		raw := []json.RawMessage{}
		if err := json.Unmarshal([]byte(req), &raw); err != nil {
			return nil, err
		}

		isVariadic := v.Type().IsVariadic()
		numIn := v.Type().NumIn()
		if (isVariadic && len(raw) < numIn-1) || (!isVariadic && len(raw) != numIn) {
			return nil, errors.New("function arguments mismatch")
		}
		args := []reflect.Value{}
		for i := range raw {
			var arg reflect.Value
			if isVariadic && i >= numIn-1 {
				arg = reflect.New(v.Type().In(numIn - 1).Elem())
			} else {
				arg = reflect.New(v.Type().In(i))
			}
			if err := json.Unmarshal(raw[i], arg.Interface()); err != nil {
				return nil, err
			}
			args = append(args, arg.Elem())
		}
		errorType := reflect.TypeOf((*error)(nil)).Elem()
		res := v.Call(args)
		switch len(res) {
		case 0:
			// No results from the function, just return nil
			return nil, nil
		case 1:
			// One result may be a value, or an error
			if res[0].Type().Implements(errorType) {
				if res[0].Interface() != nil {
					return nil, res[0].Interface().(error)
				}
				return nil, nil
			}
			return res[0].Interface(), nil
		case 2:
			// Two results: first one is value, second is error
			if !res[1].Type().Implements(errorType) {
				return nil, errors.New("second return value must be an error")
			}
			if res[1].Interface() == nil {
				return res[0].Interface(), nil
			}
			return res[0].Interface(), res[1].Interface().(error)
		default:
			return nil, errors.New("unexpected number of return values")
		}
	}

	w.mu.Lock()
	if w.destroyed {
		w.mu.Unlock()
		return errors.New("webview is destroyed")
	}
	if _, exists := w.bound[name]; exists {
		w.mu.Unlock()
		return nil
	}
	w.mu.Unlock()

	m.Lock()
	for ; bindings[index] != nil; index++ {
	}
	idx := index
	bindings[idx] = binding
	m.Unlock()

	cname := C.CString(name)
	defer C.free(unsafe.Pointer(cname))
	ctx := C.CgoWebViewBind(w.w, cname, C.uintptr_t(idx))

	w.mu.Lock()
	if w.destroyed || w.bound == nil {
		w.mu.Unlock()
		m.Lock()
		delete(bindings, idx)
		m.Unlock()
		if ctx != nil {
			C.free(ctx)
		}
		return errors.New("webview is destroyed")
	}
	w.bound[name] = bindingEntry{index: idx, ctx: ctx}
	w.mu.Unlock()
	return nil
}

func (w *webview) Unbind(name string) error {
	w.mu.Lock()
	if w.destroyed || w.w == nil {
		w.mu.Unlock()
		return nil
	}
	ent, ok := w.bound[name]
	if ok {
		delete(w.bound, name)
	}
	wPtr := w.w
	w.mu.Unlock()

	cname := C.CString(name)
	defer C.free(unsafe.Pointer(cname))
	C.CgoWebViewUnbind(wPtr, cname)

	if ok {
		m.Lock()
		delete(bindings, ent.index)
		if ent.ctx != nil {
			C.free(ent.ctx)
		}
		m.Unlock()
	}
	return nil
}
