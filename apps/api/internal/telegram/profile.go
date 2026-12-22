package telegram

import (
	"bytes"
	"context"
	_ "embed" // the pictures below
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"time"
)

// The bot's own pictures. Source: docs/brand.
var (
	//go:embed assets/avatar.jpg
	Avatar []byte
	//go:embed assets/banner.jpg
	Banner []byte
)

// SetProfilePhoto replaces the bot's picture. The photo must be a JPG.
func (c *Client) SetProfilePhoto(ctx context.Context, jpg []byte) error {
	return c.upload(ctx, "setMyProfilePhoto", map[string]any{
		"photo": map[string]string{"type": "static", "photo": "attach://avatar"},
	}, "avatar", jpg, nil)
}

// SetDescription fills the text shown in an empty chat, before "Start", and the
// line on the bot's profile page.
func (c *Client) SetDescription(ctx context.Context, long, short string) error {
	if err := c.call(ctx, "setMyDescription", map[string]any{"description": long}, nil, 10*time.Second); err != nil {
		return err
	}
	return c.call(ctx, "setMyShortDescription", map[string]any{"short_description": short}, nil, 10*time.Second)
}

// PhotoSize is one size of a photo in a message.
type PhotoSize struct {
	FileID string `json:"file_id"`
}

// SendBanner posts the banner with a caption of at most 1024 characters. The
// picture is uploaded once; Telegram keeps it from then on.
func (c *Client) SendBanner(ctx context.Context, chatID int64, html string, rows [][]Button) error {
	params := messageParams(chatID, "", rows)
	delete(params, "text")
	delete(params, "link_preview_options")
	params["caption"] = html
	if id, _ := c.banner.Load().(string); id != "" {
		params["photo"] = id
		err := c.call(ctx, "sendPhoto", params, nil, 10*time.Second)
		var te *Error
		if !errors.As(err, &te) || te.Code != http.StatusBadRequest || te.MigrateTo != 0 {
			return err
		}
	}
	params["photo"] = "attach://banner"
	var m Message
	if err := c.upload(ctx, "sendPhoto", params, "banner", Banner, &m); err != nil {
		return err
	}
	if n := len(m.Photo); n > 0 {
		c.banner.Store(m.Photo[n-1].FileID)
	}
	return nil
}

// upload is call with one JPG attached under the given name.
func (c *Client) upload(ctx context.Context, method string, params map[string]any, name string, jpg []byte, out any) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range params {
		text, ok := v.(string)
		if !ok {
			b, err := json.Marshal(v)
			if err != nil {
				return err
			}
			text = string(b)
		}
		if err := w.WriteField(k, text); err != nil {
			return err
		}
	}
	part, err := w.CreateFormFile(name, name+".jpg")
	if err != nil {
		return err
	}
	if _, err := part.Write(jpg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.post(ctx, method, w.FormDataContentType(), &body, out, 30*time.Second)
}
