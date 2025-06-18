package utils

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func Zip(srcFile string, destZip string, ucname string) error {
	//defer func() {
	//	if err := DeleteExpireZip(filepath.Dir(srcFile)); err != nil {
	//		logrus.Errorf("删除zip错误:%v", err)
	//	}
	//}()
	//defer func() {
	//	if err := os.RemoveAll(srcFile); err != nil {
	//		logrus.Errorf("移除下载目录出错:%v", err)
	//	}
	//}()
	zipfile, err := os.Create(destZip)
	if err != nil {
		return err
	}
	defer zipfile.Close()

	archive := zip.NewWriter(zipfile)
	defer archive.Close()

	filepath.Walk(srcFile, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		prefix := filepath.Dir(srcFile) + "/"
		header.Name = strings.TrimPrefix(path, prefix)
		// header.Name = path
		if info.IsDir() {
			header.Name += "/"
		} else {
			header.Method = zip.Deflate
		}

		writer, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}

		if !info.IsDir() {
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			defer file.Close()
			_, err = io.Copy(writer, file)
		}
		return err
	})

	return err
}
