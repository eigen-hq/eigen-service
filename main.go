// Eigen Service answers a company's customers: the agent does it, people decide what it may do.
package main

import (
	"embed"
	"io/fs"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-service/internal/service"
)

//go:embed all:dist
var dist embed.FS

// version is set by the release.
var version = "dev"

func main() {
	ui, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	app.Main(service.App(ui, version))
}
