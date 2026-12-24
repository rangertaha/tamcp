// Package macdext registers the macdext indicator with the talib dispatcher.
package macdext

import (
	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

func init() {
	talib.RegisterEntry(&talib.Entry{
		Name:        "macdext",
		Description: "MACDEXT with controllable MA kinds.",
		Group:       "momentum",
		Params: []talib.Param{
			{Name: "values", Type: "number[]", Required: true, Desc: "Price or input series"},
			{Name: "fast_period", Type: "int", Default: 12, Desc: "Fast window"},
			{Name: "fast_matype", Type: "string", Default: "SMA", Desc: "Moving average of fast: SMA, EMA, WMA, DEMA, TEMA, TRIMA, KAMA or T3"},
			{Name: "slow_period", Type: "int", Default: 26, Desc: "Slow window"},
			{Name: "slow_matype", Type: "string", Default: "SMA", Desc: "Moving average of slow: SMA, EMA, WMA, DEMA, TEMA, TRIMA, KAMA or T3"},
			{Name: "signal_period", Type: "int", Default: 9, Desc: "Signal line window"},
			{Name: "signal_matype", Type: "string", Default: "SMA", Desc: "Moving average of the signal line: SMA, EMA, WMA, DEMA, TEMA, TRIMA, KAMA or T3"},
		},
		Run: func(args map[string]any) (any, string, error) {
			v, err := talib.ArgFloats(args, "values")
			if err != nil {
				return nil, "", err
			}
			fp := talib.ArgInt(args, "fast_period", 12)
			fma, err := talib.MaTypeFromString(talib.ArgString(args, "fast_matype", ""))
			if err != nil {
				return nil, "", err
			}
			sp := talib.ArgInt(args, "slow_period", 26)
			sma, err := talib.MaTypeFromString(talib.ArgString(args, "slow_matype", ""))
			if err != nil {
				return nil, "", err
			}
			gp := talib.ArgInt(args, "signal_period", 9)
			gma, err := talib.MaTypeFromString(talib.ArgString(args, "signal_matype", ""))
			if err != nil {
				return nil, "", err
			}
			m, sg, h := talib.MACDEXTFn(v, fp, fma, sp, sma, gp, gma)
			return talib.Three(m, sg, h, [3]string{"macd", "signal", "histogram"}), talib.Tersum("macdext", m), nil
		},
	})
}
