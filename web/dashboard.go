// Package web embeds the dashboard and its local assets into komodo-server.
package web

import "embed"

//go:embed dashboard-preview.html
var KomodoDashboardHTML string

// Only these files may be served on the dashboard host.
//
//go:embed dashboard.css logo.svg descanso.svg manglar.svg fonts/*.woff2
var KomodoDashboardAssets embed.FS
