// Package assets contains the visual resources bundled into Corvin.
package assets

import "embed"

//go:embed schools/*.png
var Schools embed.FS

//go:embed items/*.png
var Items embed.FS

//go:embed worlds/*.png
var Worlds embed.FS

//go:embed challenge.png
var Challenge []byte

//go:embed Shermlock.ttf
var DisplayFont []byte
