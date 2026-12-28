package feed

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"autoanime/internal/model"
)

// Prefer not matching an ambiguous title to filing a batch or special as
// a regular episode. Free-form RSS subscriptions bypass this requirement.
var (
	nonEpisode    = regexp.MustCompile(`(?i)合集|合輯|全集|全\s*\d+\s*[集话話]|剧场版|劇場版|特别篇|特別篇|总集篇|總集篇|(?:^|[^a-z])(?:ova|oad|ncop|nced|pv|sp|specials?|batch)(?:\d+|[^a-z]|$)`)
	batchRange    = regexp.MustCompile(`(?i)\d(?:话|話|集)?\s*[~～+&]\s*(?:第|ep?)?\d|\d-ep?\d|(?:^|[^a-z0-9]|ep?)\d{1,4}-\d{1,4}(?:$|[^a-z0-9])|(?:^|[\[【第]|\s)\d{2,4}\s+-\s+\d{1,4}(?:\D|$)`)
	seasonEpisode = regexp.MustCompile(`(?i)s(\d{1,2})[ ._-]*e(?:p)?[ ._-]*(\d{1,4})(?:v\d+)?(?:$|[^a-z\d.]|\.(?:[a-z]|\d{3,4}p))`)
	episodeForms  = []*regexp.Regexp{
		regexp.MustCompile(`第\s*(\d{1,4})\s*[集话話回]`),
		regexp.MustCompile(`(?i)(?:^|[^a-z0-9])ep?(?:isode)?[ ._-]*(\d{1,4})(?:v\d+)?(?:$|[^a-z\d.])`),
		regexp.MustCompile(`(?i)[\[【(（]\s*(\d{1,4})(?:v\d+)?\s*(?:end|完|[话話集])?\s*[\]】)）]`),
		regexp.MustCompile(`(?i)(?:[-–—]\s*|#)(\d{1,4})(?:v\d+)?(?:\s|$|\[|【|\()`),
		regexp.MustCompile(`(?i)\s(\d{2,3})(?:v\d+)?(?:$|\s*(?:\[|【))`),
	}
	quality       = regexp.MustCompile(`(?i)(?:^|[^0-9])(?:[0-9]{3,4}[x×])?(720|1080|2160)(?:[pi]|\b|_)|(?i)\b4k\b`)
	simplified    = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:chs|sc|gb(?:2312)?|zh-hans)(?:$|[^a-z])`)
	traditional   = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:cht|tc|big5|zh-hant)(?:$|[^a-z])`)
	subtitleTypes = []struct {
		name    string
		pattern *regexp.Regexp
	}{
		{"内嵌", regexp.MustCompile(`(?i)[内內]嵌|硬字幕|(?:^|[^a-z])hard[ ._-]?subs?(?:$|[^a-z])`)},
		{"内封", regexp.MustCompile(`[内內](?:封|挂|掛)|封装字幕|封裝字幕`)},
		{"外挂", regexp.MustCompile(`外[挂掛]|外置字幕|外部字幕`)},
	}
	negatedType = regexp.MustCompile(`(?:非|无|無|不含|不带|不帶|没有|沒有)[[:space:]]*(?:[简簡繁日中英双雙语語体體]+)?(?:[内內][嵌封挂掛]|外[挂掛]|硬字幕)`)
)

// Language, file extension and codec alone never identify hard subtitles.
// Multiple or negated types are intentionally unknown, not a fallback match.
func subtitleType(title string) string {
	var found string
	for _, kind := range subtitleTypes {
		if kind.pattern.MatchString(title) {
			if found != "" || negatedType.MatchString(title) {
				return ""
			}
			found = kind.name
		}
	}
	return found
}

func ValidateRule(r model.Rule) error {
	if r.Season < 0 || r.Season > 99 || r.Offset < -9999 || r.Offset > 9999 || r.From < 0 || r.From > 9999 || r.To < 0 || r.To > 9999 || r.To != 0 && r.To < r.From {
		return errors.New("季数应为 1–99，集数应为 1–9999，结束集不能小于起始集")
	}
	if r.Season == 0 && (r.Offset != 0 || r.From != 0 || r.To != 0 || r.Series != "") {
		return errors.New("请先启用单番追踪并填写季数")
	}
	if r.Quality != "" && r.Quality != "720p" && r.Quality != "1080p" && r.Quality != "2160p" {
		return errors.New("请选择有效的分辨率")
	}
	if r.Subtitle != "" && r.Subtitle != "简" && r.Subtitle != "繁" && r.Subtitle != "简繁" {
		return errors.New("请选择有效的字幕偏好")
	}
	if r.SubtitleType != "" && r.SubtitleType != "内嵌" && r.SubtitleType != "内封" && r.SubtitleType != "外挂" {
		return errors.New("请选择有效的字幕类型")
	}
	if r.Series != "" && (len(r.Series) > 180 || strings.Trim(r.Series, " .") != r.Series || strings.ContainsAny(r.Series, `/\:*?"<>|`) || strings.IndexFunc(r.Series, unicode.IsControl) >= 0) {
		return errors.New("媒体库番名最多 180 字节，不能包含路径、特殊文件名字符或首尾空格和点")
	}
	if r.Cover != "" && !ValidCover(r.Cover) {
		return errors.New("无效的蜜柑封面编号")
	}
	return nil
}

func singleEpisode(title string, rule model.Rule) int {
	if nonEpisode.MatchString(title) || batchRange.MatchString(title) {
		return 0
	}
	var n int
	if m := seasonEpisode.FindStringSubmatch(title); m != nil {
		season, _ := strconv.Atoi(m[1])
		if season != rule.Season {
			return 0
		}
		n, _ = strconv.Atoi(m[2])
	} else {
		for i, pattern := range episodeForms {
			for _, m := range pattern.FindAllStringSubmatch(title, 4) {
				candidate, _ := strconv.Atoi(m[1])
				// Standalone years and resolution labels are common in brackets.
				if i >= 2 && (candidate >= 1900 && candidate <= 2099 || candidate == 720 || candidate == 1080 || candidate == 2160) {
					continue
				}
				n = candidate
				break
			}
			if n != 0 {
				break
			}
		}
	}
	if n <= 0 {
		return 0
	}
	n += rule.Offset
	if n < 1 || n > 9999 || n < rule.From || rule.To > 0 && n > rule.To {
		return 0
	}
	return n
}

// Select also annotates excluded releases for the read-only preview.
func Select(item *model.Item, r model.Rule) bool {
	item.Quality, item.Subtitle, item.Episode = "", "", 0
	item.SubtitleType = subtitleType(item.Title)
	if m := quality.FindStringSubmatch(item.Title); m != nil {
		item.Quality = m[1] + "p"
		if m[1] == "" {
			item.Quality = "2160p"
		}
	}
	chs, cht := simplified.MatchString(item.Title), traditional.MatchString(item.Title)
	sc, tc := strings.ContainsAny(item.Title, "简簡"), strings.Contains(item.Title, "繁")
	// A contradictory label like [CHT][简体内嵌] is not a bilingual release.
	item.LanguageConflict = chs != cht && sc != tc && chs != sc
	if (chs || sc) && !item.LanguageConflict {
		item.Subtitle = "简"
	}
	if (cht || tc) && !item.LanguageConflict {
		item.Subtitle += "繁"
	}
	if r.Season > 0 {
		item.Episode = singleEpisode(item.Title, r)
	}
	// A changed torrent target must invalidate a previous approval, while
	// rotating passkeys on the same enclosure do not.
	target := item.URL
	if u, err := url.Parse(item.URL); err == nil {
		target = downloadID(*u)
	}
	digest := sha256.Sum256([]byte(item.GUID + "\x00" + item.Title + "\x00" + target))
	item.Key = fmt.Sprintf("%x", digest[:16])
	return r.Rejection(*item) == ""
}
