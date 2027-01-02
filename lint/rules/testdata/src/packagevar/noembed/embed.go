package noembed

import "embed"

//go:embed q.sql
var FS embed.FS // want "package variable FS: move the embedded files"
