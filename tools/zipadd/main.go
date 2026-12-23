package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
)

// 用法: zipadd <src.zip> <out.zip> <file> [zip内名称]
// 保留原条目的压缩方式（resources.arsc 必须保持 Stored）。
func main() {
	if len(os.Args) < 4 {
		fmt.Println("usage: zipadd src out file [name]")
		os.Exit(2)
	}
	src, err := zip.OpenReader(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer src.Close()
	out, err := os.Create(os.Args[2])
	if err != nil {
		panic(err)
	}
	defer out.Close()
	zw := zip.NewWriter(out)
	for _, f := range src.File {
		hdr := f.FileHeader
		hdr.CRC32 = 0
		hdr.CompressedSize = 0
		hdr.CompressedSize64 = 0
		hdr.UncompressedSize = 0
		hdr.UncompressedSize64 = 0
		hdr.Flags = 0
		w, err := zw.CreateHeader(&hdr)
		if err != nil {
			panic(err)
		}
		r, err := f.Open()
		if err != nil {
			panic(err)
		}
		if _, err := io.Copy(w, r); err != nil {
			panic(err)
		}
		r.Close()
	}
	name := "classes.dex"
	if len(os.Args) > 4 {
		name = os.Args[4]
	}
	w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
	if err != nil {
		panic(err)
	}
	f, err := os.Open(os.Args[3])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if _, err := io.Copy(w, f); err != nil {
		panic(err)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
}
