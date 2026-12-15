//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/TheTitanrain/w32"
	nativedialog "github.com/sqweek/dialog"
)

func openFilesForUpload() ([]string, error) {
	buffer := make([]uint16, 65536)
	filters := utf16.Encode([]rune("所有文件"))
	filters = append(filters, 0)
	filters = append(filters, utf16.Encode([]rune("*.*"))...)
	filters = append(filters, 0, 0)
	title, err := syscall.UTF16PtrFromString("选择要上传的文件")
	if err != nil {
		return nil, err
	}
	fileDialog := w32.OPENFILENAME{
		File:    &buffer[0],
		MaxFile: uint32(len(buffer)),
		Filter:  &filters[0],
		Title:   title,
		Flags: w32.OFN_FILEMUSTEXIST |
			w32.OFN_NOCHANGEDIR |
			w32.OFN_EXPLORER |
			w32.OFN_ALLOWMULTISELECT,
	}
	fileDialog.StructSize = uint32(unsafe.Sizeof(fileDialog))
	if w32.GetOpenFileName(&fileDialog) {
		return parseWindowsOpenFileNames(buffer), nil
	}
	if errCode := w32.CommDlgExtendedError(); errCode != 0 {
		return nil, fmt.Errorf("文件选择窗口错误：%#x", errCode)
	}
	return nil, nativedialog.ErrCancelled
}
