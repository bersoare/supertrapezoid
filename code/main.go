// SPDX-License-Identifier: MIT
// Copyright Bernardo Soares

package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strings"

	"golang.org/x/perf/benchfmt"
)

type VariantMetric struct {
	Variant   string
	Impl      string
	InputSize string
	metrics   map[string]float64
}

func parseFile(filename string) ([]VariantMetric, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}

	var result []VariantMetric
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

		m := VariantMetric{
			Variant:   string(v),
			Impl:      strings.ReplaceAll(string(parts[0]), "/", ""),
			InputSize: strings.ReplaceAll(string(parts[1]), "/", ""),
			metrics:   make(map[string]float64),
		}

		for _, v := range res.Values {
			if v.OrigUnit != "" {
				m.metrics[v.OrigUnit] = v.OrigValue
			}

			if v.Unit != "" {
				m.metrics[v.Unit] = v.Value
			}
		}

		result = append(result, m)
	}

	return result, nil
}

func main() {
	file, err := os.Create("results/results.csv")
	if err != nil {
		panic(err)
	}

	defer file.Close()

	m, err := parseFile("results/results.txt")
	if err != nil {
		panic(err)
	}

	writer := csv.NewWriter(file)
	var filedata [][]string

	metricNames := func() []string {
		result := make([]string, 0)
		for metricName := range m[0].metrics {
			result = append(result, metricName)
		}

		return result
	}()

	columns := append([]string{"Variant", "InputSize", "Impl"}, metricNames...)

	filedata = append(filedata, columns)

	for _, mm := range m {
		thisRow := []string{mm.Variant, mm.InputSize, mm.Impl}
		for _, metricName := range metricNames {
			thisRow = append(thisRow, fmt.Sprintf("%.3f", mm.metrics[metricName]))
		}

		filedata = append(filedata, thisRow)
	}

	if err := writer.WriteAll(filedata); err != nil {
		panic(err)
	}

}
