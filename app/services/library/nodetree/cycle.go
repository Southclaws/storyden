package nodetree

import (
	"context"

	"github.com/Southclaws/fault"
	"github.com/Southclaws/fault/fctx"

	"github.com/Southclaws/storyden/app/resources/library"
	"github.com/Southclaws/storyden/app/resources/library/node_querier"
)

func EnsureAcyclic(ctx context.Context, querier *node_querier.Querier, child, parent library.NodeID) error {
	if child == parent {
		return fault.Wrap(ErrIdenticalParentChild, fctx.With(ctx))
	}

	ancestors, err := querier.Ancestors(ctx, []library.NodeID{parent})
	if err != nil {
		return fault.Wrap(err, fctx.With(ctx))
	}

	for _, ancestor := range ancestors {
		if ancestor == child {
			return fault.Wrap(ErrCyclicRelationship, fctx.With(ctx))
		}
	}

	return nil
}
