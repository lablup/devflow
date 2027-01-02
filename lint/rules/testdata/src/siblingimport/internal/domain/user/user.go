package user

import (
	_ "example.com/siblingimport/internal/domain/errcode"
	_ "example.com/siblingimport/internal/domain/project"             // want `of the feature "project": move what both use`
	_ "example.com/siblingimport/internal/domain/project/sub"         // want `of the feature "project": move what both use`
	_ "example.com/siblingimport/internal/domain/session/sessiontest" // want `a test-support package of the feature "session"`
	_ "example.com/siblingimport/internal/domain/user/sub"
	_ "example.com/siblingimport/internal/domain/user/usertest"
	_ "example.com/siblingimport/internal/other"
	_ "example.com/siblingimport/internal/store/order"
)
