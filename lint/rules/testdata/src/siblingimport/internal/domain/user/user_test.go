package user

import (
	_ "example.com/siblingimport/internal/domain/session/deep/sessionstoretest"
	_ "example.com/siblingimport/internal/domain/session/latest" // want `of the feature "session": move what both use`
	_ "example.com/siblingimport/internal/domain/session/sessiontest"
)
