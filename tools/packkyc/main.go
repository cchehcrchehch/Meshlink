// packkyc 把组件目录打包为 .kyc（zip 归档）。
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	src := flag.String("src", "component", "组件目录")
	out := flag.String("out", "dist/meshlink.kyc", "输出 .kyc")
	flag.Parse()

	if fi, err := os.Stat(*src); err != nil || !fi.IsDir() {
		fail(fmt.Errorf("组件目录不存在：%s", *src))
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		fail(err)
	}
	file, err := os.Create(*out)
	if err != nil {
		fail(err)
	}
	defer file.Close()

	zw := zip.NewWriter(file)
	err = filepath.Walk(*src, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, err := filepath.Rel(*src, path)
		if err != nil {
			return err
		}
		w, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(w, in)
		return err
	})
	if err != nil {
		fail(err)
	}
	if err := zw.Close(); err != nil {
		fail(err)
	}
	fmt.Printf("已生成 %s\n", *out)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "错误：", strings.TrimSpace(err.Error()))
	os.Exit(1)
}
