package names

import (
	"encoding/json"
	"strconv"
	"strings"
)

// ISO 639-1 / 639-2 codes (and a few names) -> display name.
var isoLang = map[string]string{
	"ta": "Tamil", "tam": "Tamil", "hi": "Hindi", "hin": "Hindi", "en": "English", "eng": "English",
	"te": "Telugu", "tel": "Telugu", "ml": "Malayalam", "mal": "Malayalam", "kn": "Kannada", "kan": "Kannada",
	"bn": "Bengali", "ben": "Bengali", "mr": "Marathi", "mar": "Marathi", "pa": "Punjabi", "pan": "Punjabi",
	"gu": "Gujarati", "guj": "Gujarati", "ur": "Urdu", "urd": "Urdu", "ko": "Korean", "kor": "Korean",
	"ja": "Japanese", "jpn": "Japanese", "jap": "Japanese", "zh": "Chinese", "zho": "Chinese", "chi": "Chinese",
	"cmn": "Chinese", "yue": "Cantonese", "es": "Spanish", "spa": "Spanish", "fr": "French", "fre": "French",
	"fra": "French", "de": "German", "ger": "German", "deu": "German", "ru": "Russian", "rus": "Russian",
	"ar": "Arabic", "ara": "Arabic", "th": "Thai", "tha": "Thai", "id": "Indonesian", "ind": "Indonesian",
	"pt": "Portuguese", "por": "Portuguese", "it": "Italian", "ita": "Italian", "tr": "Turkish", "tur": "Turkish",
	"ms": "Malay", "may": "Malay", "msa": "Malay", "vi": "Vietnamese", "vie": "Vietnamese", "he": "Hebrew",
	"heb": "Hebrew", "fa": "Persian", "per": "Persian", "fas": "Persian", "nl": "Dutch", "dut": "Dutch",
	"pl": "Polish", "pol": "Polish", "sv": "Swedish", "swe": "Swedish", "sa": "Sanskrit", "san": "Sanskrit",
	"bho": "Bhojpuri", "ne": "Nepali", "nep": "Nepali", "si": "Sinhala", "sin": "Sinhala",
}

// trackLang names the language of one mediainfo track ("" when unknown).
func trackLang(t map[string]any) string {
	l := strings.ToLower(strings.TrimSpace(str(t["Language"])))
	if i := strings.IndexAny(l, "-_"); i > 0 {
		l = l[:i]
	}
	if n, ok := isoLang[l]; ok {
		return n
	}
	if len(l) > 3 && l != "undetermined" { // full language name
		return strings.ToUpper(l[:1]) + l[1:]
	}
	if s := str(t["Title"]); s != "" { // fall back to a title like "Tamil 5.1"
		if _, lg, _ := scan(s); lg != "" {
			return strings.Split(lg, ", ")[0]
		}
	}
	return ""
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

func resLabel(width, height int) string {
	w := max(width, height*16/9) // 2.39:1 films have a small height but full width
	switch {
	case w >= 3500:
		return "2160p"
	case w >= 2500:
		return "1440p"
	case w >= 1700:
		return "1080p"
	case w >= 1200:
		return "720p"
	case w >= 1000:
		return "576p"
	case w >= 800:
		return "480p"
	case w >= 600:
		return "360p"
	case w > 0:
		return "240p"
	}
	return ""
}

func audioLabel(langs []string, count int) string {
	if count == 0 {
		return ""
	}
	if len(langs) == 0 {
		langs = []string{"Unknown"}
	}
	list := strings.Join(langs, ", ")
	switch {
	case count == 2:
		return "Dual Audio (" + list + ")"
	case count > 2:
		return "Multi Audio (" + list + ")"
	}
	return list
}

// FromMediaInfo reads `mediainfo --Output=JSON` output and returns what is really inside the file.
// ok is false when no audio/video track was found (for example an MP4 whose header is at the end).
func FromMediaInfo(js []byte, fileName string) (FileInfo, bool) {
	var doc struct {
		Media struct {
			Track []map[string]any `json:"track"`
		} `json:"media"`
	}
	if json.Unmarshal(js, &doc) != nil {
		return FileInfo{}, false
	}
	var width, height, nAudio int
	var codec string
	var aLangs, sLangs []string
	seen := func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	}
	nVideo, nText := 0, 0
	for _, t := range doc.Media.Track {
		switch str(t["@type"]) {
		case "Video":
			nVideo++
			if nVideo == 1 {
				width, _ = strconv.Atoi(str(t["Width"]))
				height, _ = strconv.Atoi(str(t["Height"]))
				switch f := strings.ToUpper(str(t["Format"])); f {
				case "HEVC":
					codec = "HEVC"
				case "AVC":
					codec = "x264"
				case "AV1", "VP9":
					codec = f
				}
			}
		case "Audio":
			nAudio++
			if l := trackLang(t); l != "" && !seen(aLangs, l) {
				aLangs = append(aLangs, l)
			}
		case "Text":
			nText++
			if l := trackLang(t); l != "" && !seen(sLangs, l) {
				sLangs = append(sLangs, l)
			}
		}
	}
	if nVideo == 0 && nAudio == 0 {
		return FileInfo{}, false
	}
	parts := []string{}
	if r := resLabel(width, height); r != "" {
		parts = append(parts, r)
	}
	if m := reSource.FindString(strings.Join(strings.Fields(infoSep.ReplaceAllString(fileName, " ")), " ")); m != "" {
		q := quality(m)
		if q != "N/A" {
			parts = append(parts, q)
		}
	}
	if codec != "" {
		parts = append(parts, codec)
	}
	fi := FileInfo{Quality: strings.Join(parts, " "), Lang: audioLabel(aLangs, nAudio), Sub: "None"}
	if fi.Quality == "" {
		fi.Quality = "N/A"
	}
	if fi.Lang == "" {
		fi.Lang = "N/A"
	}
	if nText > 0 {
		fi.Sub = strings.Join(sLangs, ", ")
		if fi.Sub == "" {
			fi.Sub = "Yes"
		}
	}
	return fi, true
}
