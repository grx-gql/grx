package core

import "context"

// PendingV17 identifies a deferred group or an entire streamed list.
type PendingV17 struct {
	ID    string `json:"id"`
	Path  []any  `json:"path"`
	Label string `json:"label,omitempty"`
}

// PatchV17 carries either deferred data or ordered stream items.
// SubPath is relative to the path of the corresponding pending record.
type PatchV17 struct {
	ID      string  `json:"id"`
	SubPath []any   `json:"subPath,omitempty"`
	Data    any     `json:"data,omitempty"`
	Items   []any   `json:"items,omitempty"`
	Errors  []Error `json:"errors,omitempty"`
}

// CompletedV17 retires an ID, optionally with errors that stopped delivery.
type CompletedV17 struct {
	ID     string  `json:"id"`
	Errors []Error `json:"errors,omitempty"`
}

// InitialV17 omits hasNext for a single, non-incremental result.
type InitialV17 struct {
	Data       any            `json:"data,omitempty"`
	Errors     []Error        `json:"errors,omitempty"`
	Extensions map[string]any `json:"extensions,omitempty"`
	Pending    []PendingV17   `json:"pending,omitempty"`
	HasNext    bool           `json:"hasNext,omitempty"`
}

// SubsequentV17 announces nested work and reports delivery progress.
type SubsequentV17 struct {
	Pending     []PendingV17   `json:"pending,omitempty"`
	Incremental []PatchV17     `json:"incremental,omitempty"`
	Completed   []CompletedV17 `json:"completed,omitempty"`
	HasNext     bool           `json:"hasNext"`
}

// IncrementalV17Executor supports GraphQL.js 17.0.0 ID-based delivery.
type IncrementalV17Executor interface {
	IncrementalExecutor
	ExecuteIncrementalV17(context.Context, Request, func(InitialV17) error, func(SubsequentV17) error) error
}
