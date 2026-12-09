package lyrics

import "testing"

// A set that signs its lyric with the song's name and artists, where no
// colon says the line is a credit.
func TestCreditOfSignature(t *testing.T) {
	const hail = "Hillsong Young & Free"
	cases := []struct {
		text, artist string
		want         bool
	}{
		// NetEase's head, the studio cut's set naming the live one.
		{"Wake （Live） - Hillsong Young & Free", hail, true},
		{"Wake - Hillsong Young & Free", hail, true},
		{"Wake （Live）－Hillsong Young & Free", hail, true},
		{"Hillsong Young & Free - Wake (Live)", hail, true},
		// The artists alone, and in another case.
		{"Hillsong Young & Free", hail, true},
		{"hillsong young & free", hail, true},
		// Lines of the lyric that begin alike, and a dash within a word.
		{"At break of day", hail, false},
		{"Your love untamed, it's blazing out", hail, false},
		{"Cover you as you desire", "Cover", false},
		{"Where we walk, there You'll be", hail, false},
		{"a-light - Hillsong Young & Free", hail, true},
		// Two artists, one of them on the line.
		{"Wake - 周杰伦/方文山", "周杰伦, 方文山", true},
		{"Wake - 方文山", "周杰伦, 方文山", true},
		{"", hail, false},
		{"Wake （Live） - Hillsong Young & Free", "", false},
	}
	for _, c := range cases {
		if got := CreditOf(c.text, c.artist); got != c.want {
			t.Errorf("CreditOf(%q, %q) = %v, want %v", c.text, c.artist, got, c.want)
		}
	}
}
