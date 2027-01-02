package stock

import (
	_ "example.com/siblingimport/internal/domain/errcode"
	_ "example.com/siblingimport/internal/store/order" // want `of the feature "order": move what both use`
)
