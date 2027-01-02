package a

import (
	_ "layerimportunchecked/b" // want `a\ \(box\ a\)\ imports\ b\ \(box\ b\):\ box\ a\ may\ import\ \[\]\ \(one\.yaml\)`
)
