package feed

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"regexp"
	"strings"
	"time"

	"autoanime/internal/model"
)

var coverID = regexp.MustCompile(`^[0-9]{6}/[a-zA-Z0-9_-]{1,80}\.jpg$`)

func ValidCover(id string) bool { return coverID.MatchString(id) }

func coverKey(raw string) string {
	path, _, _ := strings.Cut(raw, "?")
	key, ok := strings.CutPrefix(path, "/images/Bangumi/")
	if !ok || !ValidCover(key) {
		return ""
	}
	return key
}

func (c *Client) Calendar(ctx context.Context) ([]model.MikanOption, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := c.open(ctx, mikanOrigin+"/")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return parseCatalog(resp.Body, 0, true)
}

// Proxy only bounded Mikan thumbnails, never arbitrary URLs or HTML.
func (c *Client) Cover(ctx context.Context, key string) ([]byte, error) {
	if !ValidCover(key) {
		return nil, errors.New("无效的蜜柑封面编号")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	data, _, err := c.get(ctx, mikanOrigin+"/images/Bangumi/"+key+"?width=240&height=340", 512<<10)
	if err != nil {
		return nil, err
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 640 || cfg.Height > 960 {
		return nil, errors.New("无法识别蜜柑封面")
	}
	return data, nil
}
