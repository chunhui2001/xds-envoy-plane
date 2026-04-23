package main

// import (
// 	"fmt"
// 	"io/fs"
// 	"log"
// 	"os"
// 	"path/filepath"
// 	"strings"
// )

// func main() {
// 	root := "." // 当前目录

// 	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
// 		if err != nil {
// 			return err
// 		}

// 		if d.IsDir() {
// 			return nil // 跳过目录
// 		}

// 		if strings.HasSuffix(path, "list_files.go") || strings.Contains(path, ".git") || strings.Contains(path, "Makefile") || strings.Contains(path, "out.txt") || strings.Contains(path, "go.mod") || strings.Contains(path, "go.sum") || strings.Contains(path, "xds-envoy-plane-darwin-amd64") || strings.Contains(path, ".DS_Store") || strings.Contains(path, "RichMedias") || strings.Contains(path, "views") || strings.Contains(path, "src") || strings.Contains(path, "node_modules") {
// 			return nil // 跳过目录
// 		}

// 		// 读取文件内容
// 		data, err := os.ReadFile(path)

// 		if err != nil {
// 			log.Printf("无法读取文件 %s: %v\n", path, err)
// 			return nil
// 		}

// 		// 输出格式
// 		fmt.Printf("> %s\n", path)
// 		fmt.Println(string(data))
// 		fmt.Println() // 空行分隔文件

// 		return nil
// 	})

// 	if err != nil {
// 		log.Fatalf("遍历目录出错: %v", err)
// 	}
// }
