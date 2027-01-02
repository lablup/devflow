package embedded_test

import _ "embed"

//go:embed q.sql
var query string
