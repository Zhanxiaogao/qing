package shellapi

// 壳契约字面量单源（工单 #24）：testdata/shell-contract.json 同时钉住
// (a) Windows 壳对页面执行的全部 Eval 脚本字面量（接缝 C 钉子与 e2e 假壳夹具的
//     「回放壳 Eval」共用）；
// (b) Windows 壳 Bind 注入的 window.* 函数名清单（e2e 假壳夹具的注入名单）。
//
// 消费方：本包的钉子测试（shellnails_test.go，CI 实际执行）；e2e 假壳夹具
// （TypeScript）直接读同一 JSON 文件，无测试期代码生成。Windows 壳不 import
// 本包（文件头「零变化原则」不变）——本文件只是把字面量变成可编程读取的入库数据。

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed testdata/shell-contract.json
var shellContractJSON []byte

// ShellEval 是一段「壳 → 页面」Eval 脚本的契约条目。
type ShellEval struct {
	// ID 是稳定标识（e2e 假壳夹具按 id 回放，如 sysmenu-close-main）。
	ID string `json:"id"`
	// File 是出处壳源文件的仓库根相对路径（钉子测试按它定位校验）。
	File string `json:"file"`
	// Script 是对页面执行的脚本，逐字等于 Windows 壳源码里 .Eval( 的实参
	//（含换行与缩进）。
	Script string `json:"script"`
	// Desc 是人类说明（何时执行、对应壳契约表哪一项）。
	Desc string `json:"desc"`
}

// InjectedFunction 是 Windows 壳 Bind 注入的一个 window.* 函数名。
type InjectedFunction struct {
	// Name 与 Windows 壳 Bind 名逐字一致。
	Name string `json:"name"`
	// Group 是用途分组：openWindow（Specs 独立窗口表的开窗函数）/
	// activate（断点执行器置前）/ windowControl（窗口控制）/
	// childClose（子窗自关闭）。
	Group string `json:"group"`
}

// shellContract 是 testdata/shell-contract.json 的内存形态（schema/desc 仅文档用）。
type shellContract struct {
	Schema            string             `json:"schema"`
	Desc              string             `json:"desc"`
	Evals             []ShellEval        `json:"evals"`
	InjectedFunctions []InjectedFunction `json:"injectedFunctions"`
}

var (
	shellContractOnce sync.Once
	shellContractVal  shellContract
)

// loadShellContract 解析入库 JSON（提交进仓库的文件解析失败属程序员错误，panic）。
func loadShellContract() shellContract {
	shellContractOnce.Do(func() {
		if err := json.Unmarshal(shellContractJSON, &shellContractVal); err != nil {
			panic("shellapi: testdata/shell-contract.json 解析失败: " + err.Error())
		}
	})
	return shellContractVal
}

// ShellEvals 返回壳 Eval 字面量契约（8 条）。
func ShellEvals() []ShellEval { return loadShellContract().Evals }

// InjectedFunctions 返回 Windows 壳 Bind 注入的函数名清单（带分组，顺序即契约顺序）。
func InjectedFunctions() []InjectedFunction { return loadShellContract().InjectedFunctions }

// InjectedFunctionNames 返回注入名单的名字（顺序同 InjectedFunctions）。
func InjectedFunctionNames() []string {
	fns := InjectedFunctions()
	names := make([]string, len(fns))
	for i, f := range fns {
		names[i] = f.Name
	}
	return names
}
