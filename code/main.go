// SPDX-License-Identifier: MIT
// Copyright Bernardo Soares

package main

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"golang.org/x/perf/benchfmt"
	"gonum.org/v1/plot"
	"gonum.org/v1/plot/plotter"
	"gonum.org/v1/plot/plotutil"
	"gonum.org/v1/plot/vg"
)

type Variant string
type InputSize int

// ns/op: [Purego/scalar/1000] 123

type Metrics map[string]InputSizes
type VariantMetrics map[Variant]float64
type InputSizes map[InputSize]VariantMetrics

func titleFromMetric(s string, inputsize int) string {
	switch s {
	case "IPC":
		return "Instruction Density (IPC)" + fmt.Sprintf("-%d", inputsize)
	case "ns/op":
		return "Time/op (ns)" + fmt.Sprintf("-%d", inputsize)
	}

	return fmt.Sprintf("%s - %d", s, inputsize)
}

func parseFile(filename string) (Metrics, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}

	result := make(Metrics)
	reader := benchfmt.NewReader(f, filename)
	for reader.Scan() {
		rec := reader.Result()
		res, ok := rec.(*benchfmt.Result)
		if !ok {
			continue
		}

		v, parts := res.Name.Parts()
		if len(parts) < 2 {
			continue
		}

		variant := Variant(string(v) + string(parts[0]))
		inputSize, err := strconv.Atoi(strings.ReplaceAll(string(parts[1]), "/", ""))
		if err != nil {
			return nil, err
		}

		for _, val := range res.Values {
			if val.Unit != "" {
				if _, ok := result[val.Unit]; !ok {
					result[val.Unit] = make(InputSizes)
				}

				if _, ok := result[val.Unit][InputSize(inputSize)]; !ok {
					result[val.Unit][InputSize(inputSize)] = make(VariantMetrics)
				}

				result[val.Unit][InputSize(inputSize)][variant] = val.Value
			}

			if val.OrigUnit != "" {
				if _, ok := result[val.OrigUnit]; !ok {
					result[val.OrigUnit] = make(InputSizes)
				}

				if _, ok := result[val.OrigUnit][InputSize(inputSize)]; !ok {
					result[val.OrigUnit][InputSize(inputSize)] = make(VariantMetrics)
				}

				result[val.OrigUnit][InputSize(inputSize)][variant] = val.OrigValue
			}
		}
	}

	if r, ok := result["sec/op"]; ok {
		msOp := make(InputSizes)

		for k, v := range r {
			msOp[k] = make(VariantMetrics)
			for vn, vv := range v {
				msOp[k][vn] = vv
			}
		}

		result["ms/op"] = msOp
	}

	return result, nil
}

func collectChartValues(m VariantMetrics) ([]plotter.Values, []string) {
	// deterministic
	simdVariants := []string{"scalar", "SIMD-portable", "SIMD-128", "SIMD-256"}
	plots := make([]plotter.Values, len(simdVariants))

	for i, simd := range simdVariants {
		// Index 0 = PureGo, Index 1 = Cgo
		// (If a variant like Cgo/SIMD-portable doesn't exist in m, the map lookup returns 0)
		pureGoVal := m[Variant("PureGo/"+simd)]
		cgoVal := m[Variant("Cgo/"+simd)]
		if pureGoVal != 0 {
			plots[i] = append(plots[i], pureGoVal)
		}
		if cgoVal != 0 {
			plots[i] = append(plots[i], cgoVal)
		}
	}

	return plots, simdVariants
}

func chartScale(metricName string, p *plot.Plot) {
	switch metricName {
	case "ns/op":
		p.Y.Scale = plot.LogScale{}
		p.Y.Tick.Marker = plot.LogTicks{}
		p.Y.Min = 100
		p.Y.Max = 1e9
	}
}

func generateCharts(s Metrics) error {
	simdVariants := []string{"scalar", "SIMD-portable", "SIMD-128", "SIMD-256"}
	groups := []string{"PureGo", "Cgo"}

	for metric, byInput := range s {
		for isz, variants := range byInput {
			p := plot.New()
			p.Title.Text = titleFromMetric(metric, int(isz))

			barWidth := vg.Points(22)
			barGap := vg.Points(2)
			barStep := barWidth + barGap
			legendAdded := make(map[string]bool)

			// Iterate over each group ("PureGo" at X=0, "Cgo" at X=1)
			for groupIdx, group := range groups {
				var present []int
				for simdIdx, simd := range simdVariants {
					if _, ok := variants[Variant(group+"/"+simd)]; ok {
						present = append(present, simdIdx)
					}
				}

				totalWidth := barWidth*vg.Length(len(present)) + barGap*vg.Length(len(present)-1)
				startOffset := -totalWidth/2 + barWidth/2

				for pos, simdIdx := range present {
					simd := simdVariants[simdIdx]
					val := variants[Variant(group+"/"+simd)]

					vals := make(plotter.Values, groupIdx+1)
					vals[groupIdx] = val

					bar, err := plotter.NewBarChart(vals, barWidth)
					if err != nil {
						return err
					}

					bar.Offset = startOffset + vg.Length(pos)*barStep
					bar.LineStyle.Width = vg.Points(0.5)
					bar.Color = plotutil.Color(simdIdx)
					p.Add(bar)

					if !legendAdded[simd] {
						p.Legend.Add(simd, bar)
						legendAdded[simd] = true
					}
				}
			}

			// Format Y-axis ticks (SI prefixes)
			p.Y.Tick.Marker = plot.TickerFunc(func(min, max float64) []plot.Tick {
				ticks := plot.DefaultTicks{}.Ticks(min, max)
				for i := range ticks {
					if ticks[i].Label == "" {
						continue
					}
					v := ticks[i].Value
					abs := math.Abs(v)
					switch {
					case abs >= 1e9:
						ticks[i].Label = fmt.Sprintf("%.3gB", v/1e9)
					case abs >= 1e6:
						ticks[i].Label = fmt.Sprintf("%.3gM", v/1e6)
					case abs >= 1e3:
						ticks[i].Label = fmt.Sprintf("%.3gK", v/1e3)
					default:
						ticks[i].Label = fmt.Sprintf("%.3g", v)
					}
				}
				return ticks
			})

			p.X.Padding = vg.Points(10)
			p.X.Min = -0.65
			p.X.Max = 1.65
			p.Y.Max *= 1.15
			p.Legend.Top = true
			p.Legend.Left = false
			p.Y.Label.Text = metric
			p.NominalX(groups...)

			outFile := fmt.Sprintf("results/%s%d.png", strings.ReplaceAll(metric, "/", ""), isz)
			if err := p.Save(5*vg.Inch, 5*vg.Inch, outFile); err != nil {
				return err
			}
		}
	}

	return nil
}

func main() {
	stats, err := parseFile("results/results.txt")
	if err != nil {
		panic(err)
	}

	if err := generateCharts(stats); err != nil {
		panic(err)
	}

	fmt.Println("finished")
}
