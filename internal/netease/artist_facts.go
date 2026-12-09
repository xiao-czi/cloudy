package netease

import (
	"strconv"
	"strings"
	"time"
)

// ArtistFacts is what an artist's own page says of them beyond their name and
// songs — what they do, how many follow them, and how old they are: the facts
// NetEase's artist page asks for by flag (extFlag, creatorRoleFlag,
// subCountFlag, personalFlag), read from the two endpoints that give them.
type ArtistFacts struct {
	// Identity is the badge they are known by, "唱作音乐人" and the like.
	Identity string
	// Roles are what they are credited with, 作词, 作曲, 演唱.
	Roles []string
	// Tags are what NetEase marks them as, 入驻艺人.
	Tags []string
	// Fans is how many follow them, 0 where NetEase does not say.
	Fans int
	// Birthday is theirs in unix milliseconds, 0 where they give none, and
	// the placeholder of 1900 that NetEase gives to those who do not.
	Birthday int64
}

// nothing is NetEase's placeholder for a birthday not given.
const birthdayPlaceholder = -2209017600000

// ArtistFactsOf reads an artist's facts: their roles and badge from their
// page's head, and their followers from their account's, where they have one.
func ArtistFactsOf(id, accountID int64) ArtistFacts {
	var facts ArtistFacts
	var head struct {
		Data struct {
			Artist struct {
				Identities  []string `json:"identities"`
				IdentifyTag []string `json:"identifyTag"`
			} `json:"artist"`
			Identify struct {
				Desc string `json:"imageDesc"`
			} `json:"identify"`
			User struct {
				Birthday int64 `json:"birthday"`
			} `json:"user"`
		} `json:"data"`
	}
	form := map[string]any{"artistId": strconv.FormatInt(id, 10), "id": strconv.FormatInt(id, 10)}
	if err := weapiPost("/api/artist/head/info/get", form, &head); err != nil {
		return facts
	}
	facts.Identity = strings.TrimSpace(head.Data.Identify.Desc)
	facts.Roles = head.Data.Artist.Identities
	facts.Tags = head.Data.Artist.IdentifyTag
	if b := head.Data.User.Birthday; b > 0 && b > birthdayPlaceholder {
		facts.Birthday = b
	}
	if accountID != 0 {
		var user struct {
			Profile struct {
				Followeds int `json:"followeds"`
			} `json:"profile"`
		}
		if err := get("/api/v1/user/detail/"+strconv.FormatInt(accountID, 10), nil, &user); err == nil {
			facts.Fans = user.Profile.Followeds
		}
	}
	return facts
}

// Age is how old an artist is now, and false where they give no birthday.
func (f ArtistFacts) Age(now time.Time) (int, bool) {
	if f.Birthday <= 0 {
		return 0, false
	}
	born := time.UnixMilli(f.Birthday)
	if born.After(now) {
		return 0, false
	}
	age := now.Year() - born.Year()
	if now.YearDay() < born.YearDay() {
		age--
	}
	return age, age > 0 && age < 130
}
