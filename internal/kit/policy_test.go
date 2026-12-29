package kit

import "testing"

func TestParsePolicyIsStrict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		slots      int
		ok         bool
	}{
		{"the default file", "# POLICY\n\nreview slots: 3\n", 3, true},
		{"no setting keeps the default", "# POLICY\n", DefaultReviewSlots, true},
		{"spacing and CRLF", "  review slots :  12  \r\n", 12, true},
		{"unknown key", "review slots: 3\nclaim cap: 2\n", 0, false},
		{"duplicate key", "review slots: 3\nreview slots: 4\n", 0, false},
		{"not key: value", "review slots 3\n", 0, false},
		{"prose", "Agents may plan.\n", 0, false},
		{"zero", "review slots: 0\n", 0, false},
		{"negative", "review slots: -1\n", 0, false},
		{"words", "review slots: three\n", 0, false},
		{"leading zero", "review slots: 03\n", 0, false},
		{"empty value", "review slots:\n", 0, false},
		{"a unit", "review slots: 3 prs\n", 0, false},
		{"case matters", "Review Slots: 3\n", 0, false},
	} {
		policy, err := ParsePolicy(tc.text)
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok %t", tc.name, err, tc.ok)
			continue
		}
		if tc.ok && policy.ReviewSlots != tc.slots {
			t.Errorf("%s: slots = %d, want %d", tc.name, policy.ReviewSlots, tc.slots)
		}
	}
}
