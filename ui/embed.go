// Package ui embeds the local web interface.
package ui

import "embed"

// Files holds the plain HTML/CSS/JS UI served on 127.0.0.1.
//
//go:embed index.html style.css app.js
var Files embed.FS
