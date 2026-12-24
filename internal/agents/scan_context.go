package agents

import "context"

func contextForScan(opts scanOptions) context.Context {
	if opts.Context != nil {
		return opts.Context
	}
	return context.Background()
}
