// Group a CSV by one column and summarize a numeric column.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

type groupResult struct {
	key           string
	count         int
	sum, min, max float64
	correction    float64
}

func aggregate(input io.Reader, groupColumn, valueColumn string) ([]groupResult, error) {
	limited := &io.LimitedReader{R: input, N: 20*1024*1024 + 1}
	reader := csv.NewReader(limited)
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	groupIndex, valueIndex := -1, -1
	seen := make(map[string]bool)
	for i, name := range header {
		if i == 0 {
			name = strings.TrimPrefix(name, "\ufeff")
		}
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			return nil, fmt.Errorf("header names must be nonempty and unique")
		}
		seen[name] = true
		if name == groupColumn {
			groupIndex = i
		}
		if name == valueColumn {
			valueIndex = i
		}
	}
	if groupIndex < 0 || valueIndex < 0 {
		return nil, fmt.Errorf("group or value column not found")
	}
	groups := make(map[string]*groupResult)
	for rowNumber := 1; ; rowNumber++ {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("record %d: %w", rowNumber, err)
		}
		if rowNumber > 1000000 {
			return nil, fmt.Errorf("limit: 1000000 data records")
		}
		key := strings.TrimSpace(row[groupIndex])
		if len(key) > 1024 {
			return nil, fmt.Errorf("record %d: group key exceeds 1024 bytes", rowNumber)
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(row[valueIndex]), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 1e12 {
			return nil, fmt.Errorf("record %d: numeric value must be finite and between -1e12 and 1e12", rowNumber)
		}
		group, exists := groups[key]
		if !exists {
			if len(groups) >= 10000 {
				return nil, fmt.Errorf("limit: 10000 groups")
			}
			group = &groupResult{key: key, min: value, max: value}
			groups[key] = group
		}
		group.count++
		// Compensated summation reduces loss when adding small values to large ones.
		adjusted := value - group.correction
		next := group.sum + adjusted
		group.correction = (next - group.sum) - adjusted
		group.sum = next
		if value < group.min {
			group.min = value
		}
		if value > group.max {
			group.max = value
		}
	}
	if limited.N == 0 {
		return nil, fmt.Errorf("CSV exceeds 20 MiB")
	}
	results := make([]groupResult, 0, len(groups))
	for _, group := range groups {
		results = append(results, *group)
	}
	sort.Slice(results, func(i, j int) bool { return results[i].key < results[j].key })
	return results, nil
}

func writeReport(output io.Writer, groups []groupResult) error {
	writer := csv.NewWriter(output)
	if err := writer.Write([]string{"group", "count", "sum", "average", "min", "max"}); err != nil {
		return err
	}
	format := func(value float64) string { return strconv.FormatFloat(value, 'g', -1, 64) }
	for _, group := range groups {
		row := []string{group.key, strconv.Itoa(group.count), format(group.sum), format(group.sum / float64(group.count)), format(group.min), format(group.max)}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func run() error {
	group := flag.String("group", "", "group column name")
	value := flag.String("value", "", "numeric column name")
	flag.Parse()
	if *group == "" || *value == "" || flag.NArg() != 1 {
		return fmt.Errorf("usage: csv-group -group COLUMN -value COLUMN FILE")
	}
	file, err := os.Open(flag.Arg(0))
	if err != nil {
		return err
	}
	defer file.Close()
	results, err := aggregate(file, *group, *value)
	if err != nil {
		return err
	}
	return writeReport(os.Stdout, results)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
