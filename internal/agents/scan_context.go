package agents

import (
	"context"
	"sync"
)

var activeScanContext = struct {
	sync.Mutex
	ctx context.Context
}{}

func contextForScan(opts scanOptions) context.Context {
	if opts.Context != nil {
		return opts.Context
	}
	return context.Background()
}

func activateScanContext(ctx context.Context) func() {
	if ctx == nil {
		ctx = context.Background()
	}
	activeScanContext.Lock()
	previous := activeScanContext.ctx
	activeScanContext.ctx = ctx
	activeScanContext.Unlock()
	return func() {
		activeScanContext.Lock()
		activeScanContext.ctx = previous
		activeScanContext.Unlock()
	}
}
