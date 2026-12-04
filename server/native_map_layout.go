package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"math"
)

//go:embed native_map_seed.json
var nativeMapSeedJSON []byte

var nativeMapSeed []nativeTransform
var nativeSeedByID map[string]nativeTransform

func init() {
	if err := json.Unmarshal(nativeMapSeedJSON, &nativeMapSeed); err != nil || nativeMapSeed == nil || !validNativeTransforms(nativeMapSeed) {
		panic("invalid embedded native map seed")
	}
	nativeSeedByID = make(map[string]nativeTransform, len(nativeMapSeed))
	for _, item := range nativeMapSeed {
		nativeSeedByID[item.ID] = item
	}
}

func validNativeTransforms(items []nativeTransform) bool {
	if len(items) > 4096 {
		return false
	}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if !mapItemID.MatchString(item.ID) || seen[item.ID] || !validTransformVectors(item.Position, item.Rotation, item.Scale) {
			return false
		}
		seen[item.ID] = true
	}
	return true
}

func mergeNativeTransforms(base, overrides []nativeTransform) []nativeTransform {
	result := make([]nativeTransform, len(base), len(base)+len(overrides))
	copy(result, base)
	indices := make(map[string]int, len(base))
	for i, item := range base {
		indices[item.ID] = i
	}
	for _, item := range overrides {
		if i, ok := indices[item.ID]; ok {
			result[i] = item
		} else {
			result = append(result, item)
		}
	}
	return result
}

// Every map-detail query expands saved overrides with the server's factory
// layout, including maps saved before native models were editable.
type nativeMapLayout []nativeTransform

func (layout *nativeMapLayout) Scan(value any) error {
	raw, ok := value.([]byte)
	if !ok {
		return errors.New("expected a JSON array of native transforms")
	}
	var overrides []nativeTransform
	if err := json.Unmarshal(raw, &overrides); err != nil {
		return err
	}
	*layout = mergeNativeTransforms(nativeMapSeed, overrides)
	return nil
}

func equalNativeVector(a, b []*float64) bool {
	if len(a) != 3 || len(b) != 3 {
		return false
	}
	for i := range a {
		if a[i] == nil || b[i] == nil || math.Abs(*a[i]-*b[i]) > 1e-6 {
			return false
		}
	}
	return true
}

func (layout nativeMapLayout) changedIDs() []string {
	ids := []string{}
	for _, item := range layout {
		base, ok := nativeSeedByID[item.ID]
		if !ok || !equalNativeVector(item.Position, base.Position) || !equalNativeVector(item.Rotation, base.Rotation) || !equalNativeVector(item.Scale, base.Scale) {
			ids = append(ids, item.ID)
		}
	}
	return ids
}
