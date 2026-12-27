package main

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestGroupsAndOutput(t *testing.T) {
	data := "\ufeffCategory,Amount\nB,-2\nA,10\nA,15\n\"A,B\",4\n"
	groups, err := aggregate(strings.NewReader(data), "Category", "Amount")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 3 || groups[0].key != "A" || groups[0].count != 2 || groups[0].sum != 25 || groups[0].min != 10 || groups[0].max != 15 {
		t.Fatalf("unexpected groups: %+v", groups)
	}
	var out bytes.Buffer
	if err := writeReport(&out, groups); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&out).ReadAll()
	if err != nil || rows[1][3] != "12.5" || rows[2][0] != "A,B" {
		t.Fatalf("bad CSV output: %v %v", rows, err)
	}
}

func TestInvalidCSV(t *testing.T) {
	for _, data := range []string{"", "A,A\n1,2\n", "A,B\nx,NaN\n", "A,B\nx,Inf\n", "A,B\nx,1e13\n", "A,B\nx\n", "A,B\nx,text\n"} {
		if _, err := aggregate(strings.NewReader(data), "A", "B"); err == nil {
			t.Errorf("accepted invalid CSV %q", data)
		}
	}
	if _, err := aggregate(strings.NewReader("A,B\n"), "missing", "B"); err == nil {
		t.Fatal("accepted missing column")
	}
}

func TestHeaderOnly(t *testing.T) {
	groups, err := aggregate(strings.NewReader("A,B\n"), "A", "B")
	if err != nil || len(groups) != 0 {
		t.Fatalf("%v %v", groups, err)
	}
}
