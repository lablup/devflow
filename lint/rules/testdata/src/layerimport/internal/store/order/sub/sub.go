package sub

import (
	_ "layerimport/internal/store/order" // want `internal/store/order/sub\ \(box\ store\)\ imports\ internal/store/order\ \(box\ store\):\ box\ store\ may\ import\ \[logic\ shared\],\ and\ its\ packages\ do\ not\ import\ each\ other\ \(arch/boxes/core\.yaml\)`
)
