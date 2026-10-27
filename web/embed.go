// Package web embute a interface (index.html, app.css, app.js) no
// executavel. Quem serve e o internal/server.
package web

import "embed"

//go:embed index.html app.css app.js
var FS embed.FS
