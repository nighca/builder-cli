package game

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/goplus/builder-cli/internal/models/internal/base"
)

// Only convert numbers consumed by typed views. Unknown extension values
// remain json.Number, including values outside the float64 range.
func checkNumbers(file, schema string, cfg object) error {
	var errs []error
	check := func(ptr string, v any) {
		if n, ok := v.(json.Number); ok {
			if _, err := n.Float64(); err != nil {
				errs = append(errs, base.Problem(file, ptr, "number outside float64 range"))
			}
		}
	}
	switch schema {
	case "game/index":
		for _, key := range []string{"run", "map"} {
			size := base.Object(cfg, key)
			check("/"+key+"/width", size["width"])
			check("/"+key+"/height", size["height"])
		}
	case "game/sprite":
		check("/x", cfg["x"])
		check("/y", cfg["y"])
		pivot := base.Object(cfg, "collisionPivot")
		check("/collisionPivot/x", pivot["x"])
		check("/collisionPivot/y", pivot["y"])
		for i, v := range base.Array(cfg, "collisionShapeParams") {
			check(fmt.Sprintf("/collisionShapeParams/%d", i), v)
		}
		for name, v := range base.Object(cfg, "fAnimations") {
			check("/fAnimations/"+pointerToken(name)+"/frameFps", v.(object)["frameFps"])
		}
	case "game/sound":
		check("/rate", cfg["rate"])
		check("/sampleCount", cfg["sampleCount"])
	}
	return errors.Join(errs...)
}
