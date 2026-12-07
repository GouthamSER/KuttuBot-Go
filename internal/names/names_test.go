package names

import "testing"

func TestParse(t *testing.T) {
	cases := []struct{ in, title, year, kind, key string }{
		{"Make Me Tingle S01EP06 720p mkv", "Make Me Tingle", "", "series", "makemetingle"},
		{"Eyes.S01E01.1080p.WEB-DL.mkv", "Eyes", "", "series", "eyes"},
		{"I'm Game 2026 720p HEVC mkv", "I'm Game", "2026", "movie", "imgame|2026"},
		{"[Tag] @chan - Leo Kannada 2023 1080p mkv", "Leo", "2023", "movie", "leo|2023"},
		{"1917 2019 720p mkv", "1917", "2019", "movie", "1917|2019"},
		{"Movie Name 2026 srt", "Movie Name", "2026", "movie", "moviename|2026"},
	}
	for _, c := range cases {
		p := Parse(c.in)
		if p.Title != c.title || p.Year != c.year || p.Kind != c.kind || p.Key != c.key {
			t.Errorf("%q -> %+v", c.in, p)
		}
	}
	if Parse("Movie Name 2026 srt").IsVideo {
		t.Error("srt should not be video")
	}
	if got := Size(1536 * 1024 * 1024); got != "1.50 GB" {
		t.Error(got)
	}
}
