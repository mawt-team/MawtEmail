//go:build ignore

// yaml-check 校验部署 YAML 语法。用法:go run scripts/yaml-check.go
package main

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

func main() {
	files := []string{
		"docker-compose.yml",
		"config.docker.yaml",
		"config.example.yaml",
		"config.local.yaml",
	}
	ok := true
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Printf("%-24s READ FAIL: %v\n", f, err)
			ok = false
			continue
		}
		var v any
		if err := yaml.Unmarshal(data, &v); err != nil {
			fmt.Printf("%-24s YAML ERROR: %v\n", f, err)
			ok = false
			continue
		}
		fmt.Printf("%-24s YAML OK\n", f)
	}
	if !ok {
		os.Exit(1)
	}
}
