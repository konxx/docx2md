//go:build !windows

package ui

import "fmt"

func Run() {
	panic(fmt.Errorf("DocBridge 当前仅提供 Windows 桌面版本"))
}
