package mcp

import (
	"context"
	"slices"
	"strings"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
)

// icons are those the app draws (web/src/lib/icons.ts): it shows any other as Other's.
var icons = strings.Fields(`utensils coffee shopping-cart bus car bike fuel plane house wrench receipt wifi smartphone laptop
party-popper music gamepad-2 book-open dumbbell heart-pulse shopping-bag shirt sparkles paw-print baby graduation-cap gift
briefcase hand-coins trending-up piggy-bank landmark undo-2 circle-ellipsis`)

type addCategoryIn struct {
	spaceIn
	Kind domain.Kind `json:"kind" jsonschema:"expense or income"`
	Name string      `json:"name" jsonschema:"40 characters at most, in the language of the space's others"`
	Icon string      `json:"icon,omitempty" jsonschema:"a lucide icon among those the app has, such as dumbbell or gift: a wrong one is answered with them all; three dots when left out"`
}

func (t *tools) addCategory(ctx context.Context, me domain.User, in addCategoryIn) (category, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return category{}, err
	}
	if in.Icon == "" {
		in.Icon = "circle-ellipsis"
	}
	if !slices.Contains(icons, in.Icon) {
		return category{}, inputError("unknown icon, take one of: " + strings.Join(icons, ", "))
	}
	cs, err := t.Categories.List(ctx, ac)
	if err != nil {
		return category{}, err
	}
	// The next colour of the palette, for neighbours to differ.
	c, err := t.Categories.Create(ctx, ac, categories.New{Kind: in.Kind, Name: in.Name, Icon: in.Icon, Colour: categories.Palette[len(cs)%len(categories.Palette)]})
	return category{named{c.ID, c.Name}, c.Kind}, err
}
