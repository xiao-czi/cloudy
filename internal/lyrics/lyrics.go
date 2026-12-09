package lyrics

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A Line is a line of timed lyrics, with its translation if any, and
// when each of its words is sung.
type Line struct {
	At          time.Duration
	End         time.Duration
	Text        string
	Translation string
	// Roman is how the line reads, in the Latin alphabet: NetEase's
	// romanization of Japanese, Korean and the like, syllable by syllable.
	Roman string
	Words []Word
	// Timed says the words carry their own times, as NetEase's word-timed
	// lyrics give them; else they share the line's time evenly.
	Timed bool
}

// A Word is a word of a line, or a character of Chinese or Japanese,
// with when it is sung.
type Word struct {
	Text       string
	Start, End time.Duration
}

var lrcTime = regexp.MustCompile(`\[(\d+):(\d+)(?:[.:](\d+))?\]`)

// yrcAny finds a line of word-timed lyrics anywhere in a file: its own
// times in milliseconds, without the minutes LRC is written in.
var yrcAny = regexp.MustCompile(`(?m)^\[(\d+),(\d+)\]`)

// parseLRC reads lyrics in the LRC format, as NetEase serves them: a line
// may carry several times, and credits come as lines of their own.
func parseLRC(lrc string) []Line {
	var out []Line
	for _, raw := range strings.Split(lrc, "\n") {
		times := lrcTime.FindAllStringSubmatchIndex(raw, -1)
		if len(times) == 0 {
			continue
		}
		text := strings.TrimSpace(raw[times[len(times)-1][1]:])
		for _, m := range times {
			min, _ := strconv.Atoi(raw[m[2]:m[3]])
			sec, _ := strconv.Atoi(raw[m[4]:m[5]])
			var frac time.Duration
			if m[6] >= 0 {
				f := raw[m[6]:m[7]]
				n, _ := strconv.Atoi(f)
				frac = time.Duration(n) * time.Second
				for range len(f) {
					frac /= 10
				}
			}
			at := time.Duration(min)*time.Minute + time.Duration(sec)*time.Second + frac
			out = append(out, Line{At: at, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

var (
	yrcLine  = regexp.MustCompile(`^\[(\d+),(\d+)\]`)
	yrcTrans = regexp.MustCompile(`^t\[(\d+),(\d+)\](.*)`)
	yrcWord  = regexp.MustCompile(`\((\d+),(\d+),\d+\)([^(]*)`)
)

// parseYRC reads NetEase's word-timed lyrics: a line is
// "[start,length](start,length,0)word(start,length,0)word…", in
// milliseconds. A line marked with a t is the translation of the line it
// shares its time with, as YRCText writes them. Credits come as lines of
// JSON, which it leaves out.
func parseYRC(yrc string) []Line {
	ms := func(s string) time.Duration {
		n, _ := strconv.Atoi(s)
		return time.Duration(n) * time.Millisecond
	}
	var out []Line
	for _, raw := range strings.Split(yrc, "\n") {
		// A file written on Windows ends its lines with a carriage return,
		// which would end the last word of each.
		raw = strings.TrimSuffix(raw, "\r")
		if m := yrcTrans.FindStringSubmatch(raw); m != nil {
			if text := strings.TrimSpace(m[3]); text != "" {
				if i := yrcTranslated(out, ms(m[1])); i >= 0 {
					out[i].Translation = text
				}
			}
			continue
		}
		m := yrcLine.FindStringSubmatch(raw)
		if m == nil {
			continue
		}
		l := Line{At: ms(m[1]), Timed: true}
		l.End = l.At + ms(m[2])
		for _, w := range yrcWord.FindAllStringSubmatch(raw[len(m[0]):], -1) {
			start := ms(w[1])
			word := Word{Text: w[3], Start: start, End: start + ms(w[2])}
			if strings.TrimSpace(word.Text) == "" {
				// A space between words: it belongs to the word before.
				if n := len(l.Words); n > 0 {
					l.Words[n-1].Text += " "
				}
				continue
			}
			l.Words = append(l.Words, word)
		}
		for _, w := range l.Words {
			l.Text += w.Text
		}
		l.Text = strings.TrimSpace(l.Text)
		if l.Text != "" {
			out = append(out, l)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// yrcTranslated is the line of out a translation at time at belongs to: the
// one that starts with it, else the nearest before it.
func yrcTranslated(out []Line, at time.Duration) int {
	nearest := -1
	for i := len(out) - 1; i >= 0; i-- {
		if out[i].At == at {
			return i
		}
		if out[i].At < at && nearest < 0 {
			nearest = i
		}
	}
	return nearest
}

// Build makes the lines to show from what NetEase serves: the
// word-timed lyrics where there are some, else the timed lines, with the
// translation of each.
func Build(lrc, translation, yrc string) []Line {
	var lines []Line
	if yrc != "" {
		lines = parseYRC(yrc)
	}
	if len(lines) == 0 {
		for _, l := range parseLRC(lrc) {
			if l.Text != "" {
				lines = append(lines, l)
			}
		}
		for i := range lines {
			end := lines[i].At + 6*time.Second
			if i+1 < len(lines) {
				end = min(end, lines[i+1].At)
			}
			lines[i].End = end
			lines[i].Words = SpreadWords(lines[i].Text, lines[i].At, end)
		}
	}
	// Translations go to the line nearest their time.
	trans := parseLRC(translation)
	used := make([]bool, len(trans))
	for k, t := range trans {
		if t.Text == "" {
			continue
		}
		if best := nearest(lines, t.At); best >= 0 && lines[best].Translation == "" {
			lines[best].Translation = t.Text
			used[k] = true
		}
	}
	if yrc == "" || len(trans) == 0 {
		return lines
	}
	// Word-timed lines can start well off the timed lines a translation
	// follows, two seconds and more (#221): those left without one take it
	// through the timed line of the same words.
	var timed []Line
	var of []int // the translation of each timed line, or -1
	for _, l := range parseLRC(lrc) {
		if l.Text != "" {
			timed = append(timed, l)
			of = append(of, -1)
		}
	}
	for k, t := range trans {
		if best := nearest(timed, t.At); t.Text != "" && best >= 0 && of[best] < 0 {
			of[best] = k
		}
	}
	pair, _, _ := align(lines, timed)
	for i, j := range pair {
		if k := of[i]; j >= 0 && k >= 0 && !used[k] && lines[j].Translation == "" {
			lines[j].Translation = trans[k].Text
			used[k] = true
		}
	}
	return lines
}

// KeepTranslations gives the lines of more, word-timed lyrics from
// elsewhere, the translations of from, NetEase's, if it has any: each goes
// to the line of more of the same words, else the nearest its time, the
// sources' offset taken off (align), in place of more's own (Kugou's are
// often a machine's). Without any in from, more keeps its own.
func KeepTranslations(more, from []Line) []Line {
	has := false
	for _, f := range from {
		has = has || f.Translation != ""
	}
	if !has {
		return KeepRoman(more, from)
	}
	for i := range more {
		more[i].Translation = ""
	}
	pair, _, _ := align(more, from)
	for i, f := range from {
		if best := pair[i]; f.Translation != "" && best >= 0 && more[best].Translation == "" {
			more[best].Translation = f.Translation
		}
	}
	return KeepRoman(more, from)
}

// KeepRoman gives the lines of more the romanizations of from, each to the
// line paired with it as translations are, where more has none of its own.
func KeepRoman(more, from []Line) []Line {
	pair, _, _ := align(more, from)
	for i, f := range from {
		if f.Roman == "" {
			continue
		}
		if best := pair[i]; best >= 0 && more[best].Roman == "" {
			more[best].Roman = f.Roman
		}
	}
	return more
}

// AddRoman pairs lines with the romanization roman, an LRC: each of its
// lines goes to the line nearest its time, as translations do.
func AddRoman(lines []Line, roman string) []Line {
	for _, r := range parseLRC(roman) {
		if r.Text == "" {
			continue
		}
		if best := nearest(lines, r.At); best >= 0 && lines[best].Roman == "" {
			lines[best].Roman = r.Text
		}
	}
	return lines
}

// nearest returns the line of lines nearest at, within a second and a half,
// or -1.
func nearest(lines []Line, at time.Duration) int {
	best, bestGap := -1, 1500*time.Millisecond
	for i := range lines {
		gap := lines[i].At - at
		if gap < 0 {
			gap = -gap
		}
		if gap < bestGap {
			best, bestGap = i, gap
		}
	}
	return best
}

// mergeLyrics pairs timed lines with their translations, without words'
// own times.
func mergeLyrics(lrc, translation string) []Line {
	return Build(lrc, translation, "")
}

// SpreadWords splits text into words, each Chinese, Japanese or Korean
// character one of them, and shares the time from start to end among them
// by their lengths, for lines whose words have no times of their own.
func SpreadWords(text string, start, end time.Duration) []Word {
	var words []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			words = append(words, cur.String())
			cur.Reset()
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			if cur.Len() > 0 {
				cur.WriteRune(' ')
				flush()
			}
		case isCJK(r):
			flush()
			words = append(words, string(r))
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	if len(words) == 0 {
		return nil
	}
	total := 0
	for _, w := range words {
		total += utf8.RuneCountInString(strings.TrimSpace(w))
	}
	// Singing takes most of the line, not the pause before the next.
	span := time.Duration(float64(end-start) * 0.85)
	out := make([]Word, len(words))
	at := start
	for i, w := range words {
		d := span * time.Duration(utf8.RuneCountInString(strings.TrimSpace(w))) / time.Duration(max(total, 1))
		out[i] = Word{Text: w, Start: at, End: at + d}
		at += d
	}
	return out
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// Untimed is when the lines of plain lyrics, without times, are sung:
// never, as far as Index sees, so none is ever lit.
const Untimed = 1000 * time.Hour

// IsPlain reports whether lines are plain lyrics, without times, to show
// as they are rather than follow the song.
func IsPlain(lines []Line) bool {
	return len(lines) > 0 && lines[0].At >= Untimed
}

// FromText makes the lines of lyrics a file carries: YRC, word-timed, when
// they have its times, else LRC, timed by line, when they have those, else
// plain lines, one for each line of text.
func FromText(text string) []Line {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return nil
	}
	if yrcAny.MatchString(text) {
		if lines := Build("", "", text); len(lines) > 0 {
			return lines
		}
	}
	if lrcTime.MatchString(text) {
		return Build(text, "", "")
	}
	var lines []Line
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		t := strings.TrimSpace(raw)
		if t == "" && (len(lines) == 0 || lines[len(lines)-1].Text == "") {
			continue
		}
		lines = append(lines, Line{At: Untimed, End: Untimed, Text: t})
	}
	for len(lines) > 0 && lines[len(lines)-1].Text == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// YRCText writes lines as YRC, the word-timed lyrics NetEase serves: each
// line opens with its start and its length in milliseconds, and each word
// carries its own, so a reader lights the words as they are sung. Lines
// whose words were only timed by line give theirs evenly through it.
//
// A translation, which has no words of its own, follows its line as the
// same time marked with a t, which reads back as that line's translation:
//
//	[20686,1300](20686,120,0)Hello (20806,160,0)world
//	t[20686,1300]你好世界
func YRCText(lines []Line, translations bool) string {
	var out strings.Builder
	for _, l := range lines {
		if strings.TrimSpace(l.Text) == "" {
			continue
		}
		at := max(0, l.At)
		end := l.End
		if end <= at {
			end = at + 6*time.Second
		}
		words := l.Words
		if len(words) == 0 || !l.Timed {
			words = SpreadWords(l.Text, at, end)
			// The spaces between words belong to the word before, so that
			// the words read back as the line they were written from.
			if texts := yrcTexts(l.Text); len(texts) == len(words) {
				for i := range words {
					words[i].Text = texts[i]
				}
			}
		}
		var joined strings.Builder
		for _, w := range words {
			joined.WriteString(w.Text)
		}
		if strings.TrimSpace(joined.String()) != strings.TrimSpace(l.Text) {
			// Words that would not read back as the line go as one, which
			// keeps the line's text whole.
			words = []Word{{Text: l.Text, Start: at, End: end}}
		}
		start := at.Milliseconds()
		length := (end - at).Milliseconds()
		fmt.Fprintf(&out, "[%d,%d]", start, length)
		for _, w := range words {
			from := max(w.Start, at)
			held := w.End - from
			if held < 0 {
				held = 0
			}
			fmt.Fprintf(&out, "(%d,%d,0)%s", from.Milliseconds(), held.Milliseconds(), yrcText(w.Text))
		}
		// Files are written for Windows as well, as those of LRC are.
		out.WriteString("\r\n")
		if trans := strings.TrimSpace(l.Translation); translations && trans != "" {
			fmt.Fprintf(&out, "t[%d,%d]%s\r\n", start, length, yrcLineText(trans))
		}
	}
	return out.String()
}

// yrcLineText is text as one YRC line reads it: its lines end where the
// line does.
func yrcLineText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// yrcText is a word as YRC reads it: the parenthesis that opens a word ends
// the one before, so a word's own goes wide.
func yrcText(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "(", "（"), "\n", " ")
}

// yrcTexts splits text as SpreadWords splits it, a Chinese, Japanese or
// Korean character and a word of Latin each, keeping every rune of it: the
// spaces after a word go with it.
func yrcTexts(text string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			switch {
			case cur.Len() > 0:
				cur.WriteRune(r)
				flush()
			case len(out) > 0:
				// The space after a Chinese, Japanese or Korean character.
				out[len(out)-1] += string(r)
			}
		case isCJK(r):
			flush()
			out = append(out, string(r))
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

// Index returns the line sung at pos, or -1 before the first.
func Index(lines []Line, pos time.Duration) int {
	i := sort.Search(len(lines), func(i int) bool { return lines[i].At > pos })
	return i - 1
}

// A Quiet is a stretch of a song with nothing sung: its intro, an
// interlude, or its outro.
type Quiet struct {
	From, To time.Duration
}

// Quiets returns the stretches of a song length long, of at least least,
// in which none of lines is sung. Credits, as 作词 and 作曲, are not sung.
func Quiets(lines []Line, length, least time.Duration) []Quiet {
	if IsPlain(lines) {
		return nil
	}
	var out []Quiet
	add := func(from, to time.Duration) {
		if to-from >= least {
			out = append(out, Quiet{from, to})
		}
	}
	at := time.Duration(0)
	sung := false
	for _, l := range lines {
		if IsCredit(l.Text) {
			continue
		}
		add(at, l.At)
		at, sung = max(at, l.End), true
	}
	if sung && length > 0 {
		add(at, length)
	}
	return out
}

// creditNames are what credit lines begin with: the part of making a song,
// as a lyric set puts it before a colon. Latin names are matched beginning
// only, as a line's head may run on ("Produced by").
var creditNames = []string{
	"作词", "作曲", "编曲", "制作", "制作人", "监制", "总监", "混音", "录音", "母带", "和声", "和音", "合声",
	"吉他", "贝斯", "鼓", "键盘", "弦乐", "钢琴", "打击乐", "口琴", "萨克斯", "长笛", "出品", "发行", "版权",
	"演唱", "歌手", "演唱者", "词曲", "歌词", "企划", "统筹", "策划", "宣传", "宣发", "推广", "经纪", "封面",
	"美术", "设计", "视觉", "翻译", "校对", "题字", "字体", "书法", "导演", "摄影", "灯光", "剪辑", "调色",
	"监唱", "配唱", "人声", "后期", "艺术", "音乐", "工作室", "团队", "授权", "词", "曲",
	"OP", "SP", "Lyrics", "Lyricist", "Music", "Composer", "Composed", "Written", "Arranger", "Arranged",
	"Arrangement", "Producer", "Produced", "Vocals", "Vocal", "Chorus", "Harmony", "Backing", "Guitar",
	"Bass", "Drums", "Keys", "Piano", "Strings", "Synth", "Program", "Artwork", "Design", "Cover", "Photo",
	"Photography", "Translation", "Editor", "Director", "Camera", "Mix", "Mixed", "Mixing", "Master",
	"Mastering", "Remix", "Recording", "Recorded", "Executive", "Presented", "Label", "Publisher",
	"Management", "Studio", "Engineer", "Audio", "Sound", "Post", "Styling", "Makeup",
}

// creditHeadings are the titles a lyric set puts over its credits, as
// 【制作信息】 or Credits, which are hidden with them.
var creditHeadings = []string{
	"制作信息", "歌曲信息", "制作名单", "歌曲制作", "制作团队", "全曲制作", "音乐制作",
	"credits", "song credits", "music credits", "album credits", "the team",
}

// IsCredit reports whether a line names who made the song, as "作词 :
// 林夕", rather than being sung. A head may carry the Latin word for it too,
// as NetEase's newer sets write them ("词Lyricist：方文山"), and may be
// marked with a bullet or a bracket.
//
// The colon is what makes it a credit: without it, a line of the lyric that
// begins with a word a credit may too — "Cover you as you desire", "Written
// in the stars" — was taken for credits and went with them (the user,
// 2026-12-08: 这句怎么都没了). Sets give the colon, in one width or the
// other, almost without exception.
func IsCredit(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	if creditHeading(t) {
		return true
	}
	t = strings.TrimLeft(t, " \t　-—·|▶►●○★☆◆◇【[《(（")
	i := strings.IndexAny(t, ":：")
	if i <= 0 || i >= len(t)-1 {
		return false
	}
	head := strings.TrimSpace(t[:i])
	if head == "" || utf8.RuneCountInString(head) > 14 {
		return false
	}
	for _, n := range creditNames {
		wide := utf8.RuneCountInString(n) > 1
		if strings.EqualFold(head, n) {
			return true
		}
		if !wide {
			// 词Lyricist, 曲Composer: the part in one character, its Latin
			// name after it.
			if len(head) > len(n) && strings.EqualFold(head[:len(n)], n) && latinOnly(head[len(n):]) {
				return true
			}
			continue
		}
		if len(head) >= len(n) && strings.EqualFold(head[:len(n)], n) {
			return true
		}
	}
	return false
}

// creditSigns are the dashes a set may put between a song's name and its
// artists, as "Wake （Live） - Hillsong Young & Free". The Latin hyphen is
// among them, and a word may carry one ("a-light"): the line still has to
// name the artists on one side to be theirs.
var creditSigns = []string{" - ", "–", "—", "－", "~", "～", "·", "・", " / ", "/"}

// CreditOf reports whether text names the song rather than singing it, as
// NetEase's sets head a lyric: the song's own name on one side of a dash and
// its artists on the other, or the artists alone — a signature where no
// colon says the line is a credit. The name may differ from the one playing
// (a set writing "Wake （Live）" over the studio cut), so the artists are what
// it is matched by.
func CreditOf(text, artist string) bool {
	t := strings.TrimSpace(text)
	if t == "" || strings.TrimSpace(artist) == "" {
		return false
	}
	names := append(artistNames(artist), strings.TrimSpace(artist))
	if SameText(t, artist) {
		return true
	}
	for _, sign := range creditSigns {
		i := strings.Index(t, sign)
		if i <= 0 || i+len(sign) >= len(t) {
			continue
		}
		left := strings.TrimSpace(t[:i])
		right := strings.TrimSpace(t[i+len(sign):])
		for _, n := range names {
			if SameText(left, n) || SameText(right, n) {
				return true
			}
		}
	}
	return false
}

// artistNames splits the artists a track lists, joined by commas, into the
// names a set may write one of.
func artistNames(artist string) []string {
	names := []string{}
	for _, n := range strings.FieldsFunc(artist, func(r rune) bool {
		return r == ',' || r == '，' || r == '/' || r == '、'
	}) {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	return names
}

// SameText reports whether two names read alike across the width, case and
// spaces a set may write them in: "Hillsong Young & Free" and
// "hillsong  young & free".
func SameText(a, b string) bool { return creditFold(a) == creditFold(b) }

// creditFold is a name as it is compared: narrow, lower case, no spaces.
func creditFold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
		case r >= '！' && r <= '～':
			b.WriteRune(r - 0xFEE0)
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// latinOnly reports whether s is Latin letters and punctuation alone, as
// the "Lyricist" of 词Lyricist.
func latinOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

// creditHeading reports whether t is a title over a block of credits.
func creditHeading(t string) bool {
	h := strings.ToLower(strings.Trim(t, " \t　-—·|:："))
	h = strings.Trim(h, "【】[]()（）<>《》「」")
	h = strings.TrimSpace(h)
	if h == "" {
		return false
	}
	for _, n := range creditHeadings {
		if h == n {
			return true
		}
	}
	return false
}
