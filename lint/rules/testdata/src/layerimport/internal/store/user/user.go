package user

import (
	_ "layerimport/internal/logic"
	_ "layerimport/internal/store/order" // want `internal/store/user\ \(box\ store\)\ imports\ internal/store/order\ \(box\ store\):\ box\ store\ may\ import\ \[logic\ shared\],\ and\ its\ packages\ do\ not\ import\ each\ other\ \(arch/boxes/core\.yaml\)`
	_ "layerimport/internal/store/shared"
	_ "layerimport/internal/store/user/sub" // want `internal/store/user\ \(box\ store\)\ imports\ internal/store/user/sub\ \(box\ store\):\ box\ store\ may\ import\ \[logic\ shared\],\ and\ its\ packages\ do\ not\ import\ each\ other\ \(arch/boxes/core\.yaml\)`
)
