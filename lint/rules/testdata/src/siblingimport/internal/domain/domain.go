package domain

import (
	_ "example.com/siblingimport/internal/domain/errcode"
	_ "example.com/siblingimport/internal/domain/user" // want `of the feature "user": move what both use`
)
