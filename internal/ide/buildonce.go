package ide

import (
	"context"

	"pagezero/internal/build"
	"pagezero/internal/project"
)

// BuildOnce builds a target with the controller's compilers and the user's
// settings, outside the job queue: no session starts, nothing is published to
// the status and the build cache is not used. It is for work that needs the
// program file only (the comparison of packers). The caller owns the output
// files.
func (c *Controller) BuildOnce(ctx context.Context, p *project.Project, target string, trusted bool) (*build.Result, error) {
	set, err := c.deps.LoadSettings()
	if err != nil {
		return nil, err
	}
	return c.deps.Build(ctx, p, target, build.Options{Settings: set, Compilers: c.deps.Compilers, Trusted: trusted})
}
