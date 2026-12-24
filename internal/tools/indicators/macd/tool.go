// Package macd registers the macd indicator with the talib dispatcher.
package macd

import (
	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

func init() {
	talib.RegisterEntry(&talib.Entry{
		Name:        "macd",
		Description: "MACD. Returns macd, signal, histogram.",
		Group:       "momentum",
		Params: []talib.Param{
			{Name: "values", Type: "number[]", Required: true, Desc: "Price or input series"},
			{Name: "fast_period", Type: "int", Default: 12, Desc: "Fast window"},
			{Name: "slow_period", Type: "int", Default: 26, Desc: "Slow window"},
			{Name: "signal_period", Type: "int", Default: 9, Desc: "Signal line window"},
		},
		Run: func(args map[string]any) (any, string, error) {
			v, err := talib.ArgFloats(args, "values")
			if err != nil {
				return nil, "", err
			}
			fp := talib.ArgInt(args, "fast_period", 12)
			sp := talib.ArgInt(args, "slow_period", 26)
			gp := talib.ArgInt(args, "signal_period", 9)
			m, sg, h := talib.MACDFn(v, fp, sp, gp)
			return talib.Three(m, sg, h, [3]string{"macd", "signal", "histogram"}), talib.Tersum("macd", m), nil
		},
	})
}
