// Package ppo registers the ppo indicator with the talib dispatcher.
package ppo

import (
	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

func init() {
	talib.RegisterEntry(&talib.Entry{
		Name:        "ppo",
		Description: "Percentage Price Oscillator",
		Group:       "momentum",
		Params: []talib.Param{
			{Name: "values", Type: "number[]", Required: true, Desc: "Price or input series"},
			{Name: "fast_period", Type: "int", Default: 12, Desc: "Fast window"},
			{Name: "slow_period", Type: "int", Default: 26, Desc: "Slow window"},
			{Name: "matype", Type: "string", Default: "SMA", Desc: "Moving average: SMA, EMA, WMA, DEMA, TEMA, TRIMA, KAMA or T3"},
		},
		Run: func(args map[string]any) (any, string, error) {
			v, err := talib.ArgFloats(args, "values")
			if err != nil {
				return nil, "", err
			}
			fp := talib.ArgInt(args, "fast_period", 12)
			sp := talib.ArgInt(args, "slow_period", 26)
			mt, err := talib.MaTypeFromString(talib.ArgString(args, "matype", ""))
			if err != nil {
				return nil, "", err
			}
			out := talib.PPOFn(v, fp, sp, mt)
			return talib.One(out), talib.Tersum("ppo", out), nil
		},
	})
}
