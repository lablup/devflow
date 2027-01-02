package sub

import (
	_ "example.com/siblingimport/internal/domain/project" // want `of the feature "project": move what both use`
)
