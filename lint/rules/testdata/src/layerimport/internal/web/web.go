package web

import (
	_ "layerimport/internal/logic"
	_ "layerimport/internal/lost"
	_ "layerimport/internal/port"           // want `internal/web\ \(box\ web\)\ imports\ internal/port\ \(box\ port\):\ box\ web\ may\ import\ \[logic\]\ \(arch/boxes/entry\.yaml\)`
	_ "layerimport/internal/store/user"     // want `internal/web\ \(box\ web\)\ imports\ internal/store/user\ \(box\ store\):\ box\ web\ may\ import\ \[logic\]\ \(arch/boxes/entry\.yaml\)`
	_ "layerimport/internal/store/usertest" // want `internal/web\ \(box\ web\)\ imports\ internal/store/usertest\ \(box\ kit\):\ box\ web\ may\ import\ \[logic\]\ \(arch/boxes/entry\.yaml\)`
)
