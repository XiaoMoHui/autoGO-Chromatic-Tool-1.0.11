//go:build !windows && !darwin

package main

import nativedialog "github.com/sqweek/dialog"

func openFilesForUpload() ([]string, error) {
	path, err := nativedialog.File().Title("选择要上传的文件").Load()
	if err != nil {
		return nil, err
	}
	return []string{path}, nil
}
