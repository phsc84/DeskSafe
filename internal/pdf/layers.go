package pdf

import (
	"context"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// The layers of a PDF are listed in its catalog, with whether they show, print and are locked. A viewer shows
// a layer that isn't in the list, so without it what was hidden would be seen (SF-43).

// layersOf returns the list of layers of a document, or nil.
func layersOf(pc *model.Context) (types.Dict, error) {
	root, err := pc.Catalog()
	if err != nil {
		return nil, err
	}
	return pc.DereferenceDict(root["OCProperties"])
}

// optimizeContext is pdfcpu's lossless optimizing, which stores what is equal once. Two layers with the same name
// are equal for it, though one may be hidden: what is drawn on it would get the other one (SF-51). So each has a
// number of its own meanwhile.
func optimizeContext(ctx context.Context, pc *model.Context) error {
	const number = "DeskSafeNumber"
	list, err := layersOf(pc)
	if err != nil {
		return err
	}
	groups, err := pc.DereferenceArray(list["OCGs"])
	if err != nil {
		return err
	}
	var layers []types.Dict
	for i, o := range groups {
		d, err := pc.DereferenceDict(o)
		if err != nil {
			return err
		}
		if d != nil {
			d[number] = types.Integer(i)
			layers = append(layers, d)
		}
	}
	err = api.OptimizeContext(ctx, pc)
	for _, d := range layers {
		delete(d, number)
	}
	return err
}

// addLayers adds the layers of another file, whose objects pc has already.
func addLayers(pc *model.Context, from types.Dict) error {
	if from == nil {
		return nil
	}
	root, err := pc.Catalog()
	if err != nil {
		return err
	}
	to, err := pc.DereferenceDict(root["OCProperties"])
	if err != nil {
		return err
	}
	if to == nil {
		root["OCProperties"] = from
		return nil
	}
	shown, err := namedStates(pc, to)
	if err != nil {
		return err
	}
	more, err := namedStates(pc, from)
	if err != nil {
		return err
	}
	for _, k := range []string{"ON", "OFF", "Order", "RBGroups", "Locked", "AS"} {
		if err := join(pc, shown, more, k); err != nil {
			return err
		}
	}
	to["D"] = shown
	if err := join(pc, to, from, "OCGs"); err != nil {
		return err
	}
	return join(pc, to, from, "Configs")
}

// namedStates returns what a list of layers says about them, with every hidden one named: BaseState, which holds
// for all that aren't named, would hold for those of the other file, too.
func namedStates(pc *model.Context, layers types.Dict) (types.Dict, error) {
	d, err := pc.DereferenceDict(layers["D"])
	if err != nil {
		return nil, err
	}
	if d == nil {
		return types.Dict{}, nil
	}
	base, err := pc.Dereference(d["BaseState"])
	if err != nil {
		return nil, err
	}
	delete(d, "BaseState")
	if base != types.Name("OFF") {
		return d, nil
	}
	all, err := pc.DereferenceArray(layers["OCGs"])
	if err != nil {
		return nil, err
	}
	on, err := pc.DereferenceArray(d["ON"])
	if err != nil {
		return nil, err
	}
	named := map[types.Object]bool{}
	for _, o := range on {
		if r, ok := o.(types.IndirectRef); ok {
			named[r] = true
		}
	}
	off := types.Array{}
	for _, o := range all {
		if r, ok := o.(types.IndirectRef); ok && !named[r] {
			off = append(off, r)
		}
	}
	d["OFF"] = off
	return d, nil
}

// join adds the list from[key] to the list to[key].
func join(pc *model.Context, to, from types.Dict, key string) error {
	a, err := pc.DereferenceArray(to[key])
	if err != nil {
		return err
	}
	b, err := pc.DereferenceArray(from[key])
	if err != nil {
		return err
	}
	if len(b) > 0 {
		to[key] = append(append(types.Array{}, a...), b...)
	}
	return nil
}
