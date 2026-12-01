package document

import "testing"

func TestSectionNumberer(t *testing.T) {
	tests := []struct {
		name   string
		levels []int
		want   []string
	}{
		{
			name:   "top_level_sequence",
			levels: []int{1, 1, 1},
			want:   []string{"1.", "2.", "3."},
		},
		{
			name:   "nested_levels",
			levels: []int{1, 2, 3, 3, 2, 1, 2},
			want:   []string{"1.", "1.1", "1.1.1", "1.1.2", "1.2", "2.", "2.1"},
		},
		{
			name:   "level_one_restarts_deeper_levels",
			levels: []int{1, 2, 3, 1, 3},
			want:   []string{"1.", "1.1", "1.1.1", "2.", "2.1.1"},
		},
		{
			name:   "opens_at_level_two",
			levels: []int{2, 2, 3},
			want:   []string{"1.1", "1.2", "1.2.1"},
		},
		{
			name:   "opens_at_level_three",
			levels: []int{3, 1},
			want:   []string{"1.1.1", "2."},
		},
		{
			name:   "clamps_out_of_range_levels",
			levels: []int{0, MaxHeadingLevel + 5},
			want:   []string{"1.", "1.1.1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var numberer SectionNumberer
			got := make([]string, len(tt.levels))
			for index, level := range tt.levels {
				got[index] = numberer.Next(level)
			}

			if len(got) != len(tt.want) {
				t.Fatalf("got %v numbers, want %v", got, tt.want)
			}
			for index := range tt.want {
				if got[index] != tt.want[index] {
					t.Errorf("number %d = %q, want %q", index+1, got[index], tt.want[index])
				}
			}
		})
	}
}

func TestNumberHeadingsReadingOrder(t *testing.T) {
	doc := emptyDoc(
		heading(1, "Intro"),
		Node{Type: "blockquote", Content: []Node{
			heading(2, "Quoted"),
		}},
		bulletList(listItem(
			heading(3, "In list"),
		)),
		tableWithCells(
			row(
				cell("tableCell", nil, heading(1, "In cell")),
			),
		),
	)

	got := NumberHeadings(doc)
	want := []string{"1.", "1.1", "1.1.1", "2."}
	if len(got) != len(want) {
		t.Fatalf("NumberHeadings = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("heading %d = %q, want %q", index+1, got[index], want[index])
		}
	}

	if nilDocNumbers := NumberHeadings(nil); nilDocNumbers != nil {
		t.Errorf("NumberHeadings(nil) = %v, want nil", nilDocNumbers)
	}
}
