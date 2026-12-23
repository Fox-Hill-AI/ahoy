// Package web holds the app that runs in a browser: the phone, the Helm, and
// everything a family sees while setting up.
package web

import (
	"embed"
	"io/fs"
)

//go:embed app
var files embed.FS

// App is the web app. It has no build step: what is in the folder is what runs.
func App() fs.FS {
	app, err := fs.Sub(files, "app")
	if err != nil {
		panic(err) // the folder is built in
	}
	return app
}
