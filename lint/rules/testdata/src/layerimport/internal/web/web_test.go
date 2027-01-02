package web_test

import (
	_ "layerimport/internal/port" // want `internal/web\ \(box\ web\)\ imports\ internal/port\ \(box\ port\):\ box\ web\ may\ import\ \[kit\ logic\ store\]\ in\ test\ files\ \(arch/boxes/entry\.yaml\)`
	_ "layerimport/internal/store/user"
	_ "layerimport/internal/store/usertest"
	_ "layerimport/internal/web"
)
