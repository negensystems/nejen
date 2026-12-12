package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestBreadcrumb(t *testing.T) {
	tests := []struct {
		name  string
		stack []level
		want  string
	}{
		{
			name:  "root alone",
			stack: []level{{title: "NEJEN"}},
			want:  "NEJEN",
		},
		{
			name:  "one level down",
			stack: []level{{title: "NEJEN"}, {title: "Theme"}},
			want:  "NEJEN › THEME",
		},
		{
			// The path the breadcrumb exists for: two levels in, where the old
			// in-place expansion left nothing on screen saying where you were.
			name:  "two levels down",
			stack: []level{{title: "NEJEN"}, {title: "Theme"}, {title: "Wallpaper"}},
			want:  "NEJEN › THEME › WALLPAPER",
		},
		{
			// Labels from `each` are whatever the command printed, so they
			// arrive in arbitrary case and have to be normalised like the rest.
			name:  "mixed case is normalised",
			stack: []level{{title: "NEJEN"}, {title: "Theme"}, {title: "rose-pine"}},
			want:  "NEJEN › THEME › ROSE-PINE",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := breadcrumb(tc.stack); got != tc.want {
				t.Errorf("breadcrumb() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLevelLabels(t *testing.T) {
	items := []HubItem{
		{Label: "Wallpaper", Menu: "wallpaper"},
		{Label: "Pick theme", Each: "nejen theme list", Run: "nejen theme set {}"},
		{Label: "Doctor", Run: "nejen doctor"},
	}

	// Submenus and `each` rows both open another level, so both are marked;
	// leaves are padded to the same width so the labels stay in one column.
	want := []string{
		"▸ Wallpaper",
		"▸ Pick theme",
		"  Doctor",
	}

	if got := levelLabels(items); !reflect.DeepEqual(got, want) {
		t.Errorf("levelLabels() = %q, want %q", got, want)
	}
}

// levelLabels feeds pick(), which maps the chosen row back to an item by
// index, so the two must stay the same length and order.
func TestLevelLabelsIndexAlignment(t *testing.T) {
	items := []HubItem{
		{Label: "A", Menu: "sub"},
		{Label: "B", Run: "true"},
		{Label: "C", Each: "echo x", Run: "echo {}"},
	}

	labels := levelLabels(items)
	if len(labels) != len(items) {
		t.Fatalf("levelLabels() returned %d rows for %d items", len(labels), len(items))
	}
	for i, item := range items {
		if !contains(labels[i], item.Label) {
			t.Errorf("row %d is %q, expected it to carry label %q", i, labels[i], item.Label)
		}
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) &&
		haystack[len(haystack)-len(needle):] == needle
}

func TestEachLinesReachRunAsData(t *testing.T) {
	hostile := []string{
		`Misty Ridge`,
		`x'; echo injected; '`,
		`a"b $(echo injected) ` + "`echo injected`",
		`--flag; echo injected`,
	}
	for tmpl, wrap := range map[string][2]string{
		`printf '%s|' {}`:                    {"", "|"},
		`printf '%s|' '{}'`:                  {"", "|"},
		`printf '%s|' "{}"`:                  {"", "|"},
		`printf '%s|' 'Picked {} now'`:       {"Picked ", " now|"},
		`printf '%s|' "Picked {} now"`:       {"Picked ", " now|"},
		`printf '%s|' "{}0"`:                 {"", "0|"},
		`printf '%s|' pre\'{}`:               {"pre'", "|"},
		`printf '%s|' "say \"{}\""`:          {`say "`, `"|`},
		`printf '%s|' {} && printf '%s|' {}`: {"", "|"},
	} {
		for _, line := range hostile {
			want := wrap[0] + line + wrap[1]
			if strings.Count(tmpl, "{}") == 2 {
				want += want
			}
			out, err := hubCommand(eachCommand(tmpl), line).Output()
			if err != nil {
				t.Fatalf("%s with %q: %v", tmpl, line, err)
			}
			if string(out) != want {
				t.Errorf("%s with %q printed %q, want %q", tmpl, line, out, want)
			}
		}
	}
}

func TestExpandKeepsLinesOutOfTheScript(t *testing.T) {
	items := expand(HubItem{Each: `printf '%s\n' "Misty Ridge" "it's"`, Run: "nejen theme bg set {}"})
	if len(items) != 2 {
		t.Fatalf("expand() returned %d items, want 2", len(items))
	}
	for i, want := range []string{"Misty Ridge", "it's"} {
		if items[i].Label != want || items[i].Run != `nejen theme bg set "$1"` || !reflect.DeepEqual(items[i].args, []string{want}) {
			t.Errorf("item %d = %+v, want label and arg %q with the line kept out of Run", i, items[i], want)
		}
	}
}
