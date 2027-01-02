package blankimport

import (
	_ "blankimport/driver"
	_ "blankimport/driver/extra" // want `blank import "blankimport/driver/extra"`
	_ "blankimport/other"        // want `blank import "blankimport/other": import it by name`

	e "embed"
)

var _ e.FS
