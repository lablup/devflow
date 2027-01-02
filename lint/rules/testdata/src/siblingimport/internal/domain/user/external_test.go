package user_test

import (
	_ "example.com/siblingimport/internal/domain/session" // want `of the feature "session": move what both use`
	_ "example.com/siblingimport/internal/domain/session/sessiontest"
)
