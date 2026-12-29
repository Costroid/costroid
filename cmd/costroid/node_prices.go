package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/nodes"
	"github.com/Costroid/costroid/internal/prices"
)

// nodePrices prices the nodes that costroid.yml names for the clusters.
type nodePrices struct {
	// bundle holds the prices to read first, and is nil where there is none. A
	// node it has no prices for is priced from its provider's list.
	bundle *prices.Bundle
	source priceSource
	at     time.Time
	now    func() time.Time
	stderr io.Writer
	read   map[nodes.Named]*focusfile.Node
}

// of is the node with its size and its price. Without them the change still
// says what it asks for, so a price that cannot be read is a warning.
func (p *nodePrices) of(ctx context.Context, named nodes.Named) *focusfile.Node {
	if node, read := p.read[named]; read {
		return node
	}
	node, err := p.price(ctx, named)
	if err != nil {
		fmt.Fprintf(p.stderr, "costroid: warning: the node %s in %s has no price here: %v\n", named.Type, named.Region, err)
		node = &focusfile.Node{Type: named.Type, Region: named.Region, Unpriced: focusfile.NodeUnread}
	}
	if p.read == nil {
		p.read = map[nodes.Named]*focusfile.Node{}
	}
	p.read[named] = node
	return node
}

func (p *nodePrices) price(ctx context.Context, named nodes.Named) (*focusfile.Node, error) {
	options, err := named.Options(p.at)
	if err != nil {
		return nil, err
	}
	if options != nil {
		needs, err := nodes.Needs(options)
		if err != nil {
			return nil, err
		}
		options.Bundle = p.bundle
		if !holds(p.bundle, needs) {
			if options.Bundle, err = p.source(ctx, needs, p.now, p.stderr); err != nil {
				return nil, err
			}
		}
		if !holds(options.Bundle, needs) {
			return nil, errors.New("the prices of its machine types were not built, as the lines above say")
		}
	}
	return named.Read(options, p.at)
}

// holds says that the bundle has the price list each need names. One that a
// workflow brings may be built for a plan with no machine in it.
func holds(bundle *prices.Bundle, needs []estimate.Need) bool {
	return bundle != nil && !slices.ContainsFunc(needs, func(need estimate.Need) bool {
		_, err := bundle.Values(need.Provider, need.Service, need.Location, "")
		return err != nil
	})
}
