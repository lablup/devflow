package embedded

import "embed"

//go:embed q.sql
var FS embed.FS

var (
	//go:embed q.sql
	Query string
)

var other = 1 // want "package variable other"
