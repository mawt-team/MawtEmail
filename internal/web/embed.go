// Package web 内嵌 Webmail 与管理端前端构建产物。
// 构建流程:web/ 与 admin/ 下 npm run build 后把 dist 复制到本目录(见 scripts/build.ps1)。
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

//go:embed all:admindist
var admindist embed.FS

// FS 是去掉 dist 前缀的静态资源文件系统,可直接供 http.FileServer 使用。
var FS fs.FS

// AdminFS 是管理端前端(admindist)去掉前缀的静态资源文件系统。
var AdminFS fs.FS

func init() {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	FS = sub
	adminSub, err := fs.Sub(admindist, "admindist")
	if err != nil {
		panic(err)
	}
	AdminFS = adminSub
}
