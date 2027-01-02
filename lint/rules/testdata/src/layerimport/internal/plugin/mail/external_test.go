package mail_test

import (
	_ "layerimport/internal/plugin/chat" // want `internal/plugin/mail\ \(box\ plugin\)\ imports\ internal/plugin/chat\ \(box\ plugin\):\ box\ plugin\ may\ import\ \[kit\]\ in\ test\ files,\ and\ its\ packages\ do\ not\ import\ each\ other\ \(arch/boxes/core\.yaml\)`
	_ "layerimport/internal/plugin/mail"
)
