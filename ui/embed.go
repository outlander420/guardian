// Package ui embeds the local web interface and its bundled fonts.
package ui

import "embed"

// Files holds the plain HTML/CSS/JS UI and the bundled Schibsted Grotesk and IBM Plex Mono fonts served on 127.0.0.1.
//
//go:embed index.html style.css app.js fonts/*.woff2 fonts/*.txt
var Files embed.FS
