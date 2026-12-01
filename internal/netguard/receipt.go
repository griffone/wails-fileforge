package netguard

import (
	"context"
	"sync"

	"fileforge-desktop/internal/models"
)

type receiptKey struct{}

// Receipt accumulates the network operations of one job. A job that never
// dials reports Used=false; a job whose only traffic was a child process reports
// AttributedOnly=true because FileForge cannot measure those bytes.
type Receipt struct {
	mu         sync.Mutex
	operations int
	goOps      int
	attributed int
}

// NewReceipt creates an empty receipt. The job engine attaches one per job.
func NewReceipt() *Receipt {
	return &Receipt{}
}

// WithReceipt attaches r to ctx. It is a no-op when r is nil.
func WithReceipt(ctx context.Context, r *Receipt) context.Context {
	if r == nil {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}

	return context.WithValue(ctx, receiptKey{}, r)
}

// ReceiptFrom returns the job receipt attached to ctx, if any.
func ReceiptFrom(ctx context.Context) *Receipt {
	if ctx == nil {
		return nil
	}
	receipt, _ := ctx.Value(receiptKey{}).(*Receipt)

	return receipt
}

func (r *Receipt) record(attributed bool) {
	if r == nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.operations++
	if attributed {
		r.attributed++
	} else {
		r.goOps++
	}
}

// Summary is the JobResult.network value for this job.
func (r *Receipt) Summary() models.JobNetwork {
	if r == nil {
		return models.JobNetwork{}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	used := r.operations > 0

	return models.JobNetwork{
		Used:           used,
		Operations:     r.operations,
		AttributedOnly: used && r.goOps == 0,
	}
}
