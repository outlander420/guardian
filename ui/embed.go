// Package ui embeds the local web interface.
package ui

import "embed"

// Files holds the plain HTML/CSS/JS UI and its bundled fonts, served on 127.0.0.1.
//
//go:embed index.html style.css app.js fonts/bitter-latin.woff2 fonts/atkinson-next-latin.woff2
var Files embed.FS
