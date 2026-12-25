package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// configurationWriteChecker checks a role's write of one configuration key
// against the configuration file the conversation was opened from, as it now
// stands, through config.WriteRoleKey. It reads the file and writes nothing:
// the content it returns is what the file would hold, and landing it is a
// reviewed run's (docs/designs/portable-agent-configuration.md, section 6).
type configurationWriteChecker struct {
	path string
}

func (c configurationWriteChecker) CheckRoleWrite(_ context.Context, write config.RoleWrite) ([]byte, error) {
	if c.path == "" {
		return nil, fmt.Errorf("this conversation was opened from no configuration file, so there is nothing to check %s against", write.Key)
	}
	content, err := os.ReadFile(c.path)
	if err != nil {
		return nil, fmt.Errorf("read the project's configuration to check the write of %s: %w", write.Key, err)
	}
	return config.WriteRoleKey(c.path, content, write, readRoleActivations)
}
