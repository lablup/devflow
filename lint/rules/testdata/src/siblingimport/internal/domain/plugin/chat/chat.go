package chat

import (
	_ "example.com/siblingimport/internal/domain/plugin/mail" // want `of the feature "mail": move what both use`
	_ "example.com/siblingimport/internal/domain/project"
)
