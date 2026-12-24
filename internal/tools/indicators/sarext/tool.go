// Package sarext registers the sarext indicator with the talib dispatcher.
package sarext

import (
	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

func init() {
	talib.RegisterEntry(&talib.Entry{
		Name:        "sarext",
		Description: "Extended Parabolic SAR with separate long/short AF. Values are positive when short, TA-Lib returns them negative.",
		Group:       "overlap",
		Params: []talib.Param{
			{Name: "high", Type: "number[]", Required: true, Desc: "High prices"},
			{Name: "low", Type: "number[]", Required: true, Desc: "Low prices"},
			{Name: "start_value", Type: "float", Default: 0, Desc: "Starts long at this value, or short when negative (0 detects it)"},
			{Name: "offset_on_reverse", Type: "float", Default: 0, Desc: "Added to the stop on a reversal, as a fraction"},
			{Name: "acceleration_init_long", Type: "float", Default: 0.02, Desc: "First acceleration factor when long"},
			{Name: "acceleration_long", Type: "float", Default: 0.02, Desc: "Acceleration factor step when long"},
			{Name: "acceleration_max_long", Type: "float", Default: 0.2, Desc: "Largest acceleration factor when long"},
			{Name: "acceleration_init_short", Type: "float", Default: 0.02, Desc: "First acceleration factor when short"},
			{Name: "acceleration_short", Type: "float", Default: 0.02, Desc: "Acceleration factor step when short"},
			{Name: "acceleration_max_short", Type: "float", Default: 0.2, Desc: "Largest acceleration factor when short"},
		},
		Run: func(args map[string]any) (any, string, error) {
			h, err := talib.ArgFloats(args, "high")
			if err != nil {
				return nil, "", err
			}
			l, err := talib.ArgFloats(args, "low")
			if err != nil {
				return nil, "", err
			}
			out := talib.SAREXTFn(h, l,
				talib.ArgFloat(args, "start_value", 0),
				talib.ArgFloat(args, "offset_on_reverse", 0),
				talib.ArgFloat(args, "acceleration_init_long", 0.02),
				talib.ArgFloat(args, "acceleration_long", 0.02),
				talib.ArgFloat(args, "acceleration_max_long", 0.2),
				talib.ArgFloat(args, "acceleration_init_short", 0.02),
				talib.ArgFloat(args, "acceleration_short", 0.02),
				talib.ArgFloat(args, "acceleration_max_short", 0.2))
			return talib.One(out), talib.Tersum("sarext", out), nil
		},
	})
}
