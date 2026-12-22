// Package telegram is a minimal, standard-library Telegram Bot API client. It
// covers only what Pulse needs: identify the bot, read updates while a chat is
// being linked, and send messages.
//
// The bot token is part of every request URL, so transport errors are unwrapped
// before they are returned: a *url.Error would otherwise print the token into
// logs and API responses.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// DefaultBaseURL is the public Bot API. It can be pointed at a self-hosted Bot
// API server where api.telegram.org is unreachable.
const DefaultBaseURL = "https://api.telegram.org"

// Client talks to the Bot API as one bot.
type Client struct {
	base  string
	token string
	http  *http.Client
	// banner is the id Telegram gave the uploaded banner.
	banner atomic.Value
}

// New returns a client, or nil when no token is configured.
func New(baseURL, token string) *Client {
	if token == "" {
		return nil
	}
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		base:  strings.TrimRight(baseURL, "/"),
		token: token,
		http: &http.Client{
			// Never replay a URL that carries the token to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Error is a request Telegram answered and refused.
type Error struct {
	Code        int
	Description string
	RetryAfter  time.Duration
	// MigrateTo is set when a group became a supergroup under a new id.
	MigrateTo int64
}

func (e *Error) Error() string { return fmt.Sprintf("telegram: %s (%d)", e.Description, e.Code) }

// Bot identifies the configured bot.
type Bot struct {
	ID       int64  `json:"id"`
	Name     string `json:"first_name"`
	Username string `json:"username"`
}

// Chat is where a message came from.
type Chat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

// DisplayName is the title of a channel or group, or the person's name.
func (c Chat) DisplayName() string {
	for _, v := range []string{c.Title, c.FirstName, c.Username} {
		if v != "" {
			return v
		}
	}
	return "Telegram chat"
}

// Message is the subset of a message Pulse reads.
type Message struct {
	ID   int64  `json:"message_id"`
	Chat Chat   `json:"chat"`
	From *User  `json:"from"` // absent for channel posts
	Date int64  `json:"date"`
	Text string `json:"text"`
	// Photo is set on a picture message, whose text cannot be edited.
	Photo []PhotoSize `json:"photo"`
}

// User is the person behind a message, a button press or a membership change.
type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
}

// Member is the bot's standing in a chat.
type Member struct {
	Status          string `json:"status"`
	CanPostMessages bool   `json:"can_post_messages"`
}

// MemberUpdate says the bot was added to, changed in or removed from a chat.
type MemberUpdate struct {
	Chat Chat   `json:"chat"`
	From User   `json:"from"`
	Date int64  `json:"date"`
	New  Member `json:"new_chat_member"`
}

// Callback is a press of an inline button.
type Callback struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Data    string   `json:"data"`
	Message *Message `json:"message"` // the message the button is on
}

// Button styles. An app that does not know them shows a plain button.
const (
	Primary = "primary"
	Success = "success"
	Danger  = "danger"
)

// Button is one inline button: a link, or data sent back to the bot.
type Button struct {
	Text  string `json:"text"`
	Style string `json:"style,omitempty"`
	URL   string `json:"url,omitempty"`
	Data  string `json:"callback_data,omitempty"`
}

// Update is one incoming event.
type Update struct {
	ID          int64         `json:"update_id"`
	Message     *Message      `json:"message"`
	ChannelPost *Message      `json:"channel_post"`
	Membership  *MemberUpdate `json:"my_chat_member"`
	Callback    *Callback     `json:"callback_query"`
}

// Any returns whichever message the update carries, or nil.
func (u Update) Any() *Message {
	if u.ChannelPost != nil {
		return u.ChannelPost
	}
	return u.Message
}

// GetMe returns the bot behind the token; it fails when the token is invalid.
func (c *Client) GetMe(ctx context.Context) (*Bot, error) {
	var b Bot
	if err := c.call(ctx, "getMe", map[string]any{}, &b, 10*time.Second); err != nil {
		return nil, err
	}
	return &b, nil
}

// GetUpdates long-polls for messages after offset.
func (c *Client) GetUpdates(ctx context.Context, offset int64, wait time.Duration) ([]Update, error) {
	var out []Update
	err := c.call(ctx, "getUpdates", map[string]any{
		"offset":          offset,
		"timeout":         int(wait.Seconds()),
		"allowed_updates": []string{"message", "channel_post", "my_chat_member", "callback_query"},
	}, &out, wait+10*time.Second)
	return out, err
}

// SendMessage posts an HTML-formatted message to a chat, with one inline button
// per row.
func (c *Client) SendMessage(ctx context.Context, chatID int64, html string, buttons ...Button) error {
	rows := make([][]Button, len(buttons))
	for i, b := range buttons {
		rows[i] = []Button{b}
	}
	_, err := c.Send(ctx, chatID, html, rows)
	return err
}

// Send is SendMessage with full control over the button rows. It returns the
// message id, for editing it later.
func (c *Client) Send(ctx context.Context, chatID int64, html string, rows [][]Button) (int64, error) {
	var m Message
	err := c.call(ctx, "sendMessage", messageParams(chatID, html, rows), &m, 10*time.Second)
	return m.ID, err
}

// Edit replaces a message the bot sent earlier, buttons included.
func (c *Client) Edit(ctx context.Context, chatID, messageID int64, html string, rows [][]Button) error {
	params := messageParams(chatID, html, rows)
	params["message_id"] = messageID
	err := c.call(ctx, "editMessageText", params, nil, 10*time.Second)
	var te *Error
	if errors.As(err, &te) && strings.Contains(te.Description, "message is not modified") {
		return nil
	}
	return err
}

func messageParams(chatID int64, html string, rows [][]Button) map[string]any {
	params := map[string]any{
		"chat_id":              chatID,
		"text":                 html,
		"parse_mode":           "HTML",
		"link_preview_options": map[string]any{"is_disabled": true},
	}
	if len(rows) > 0 {
		params["reply_markup"] = map[string]any{"inline_keyboard": rows}
	}
	return params
}

// Command is one entry of the bot's menu.
type Command struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// SetPrivateCommands fills the menu people see in a private chat with the bot.
func (c *Client) SetPrivateCommands(ctx context.Context, commands []Command) error {
	return c.call(ctx, "setMyCommands", map[string]any{
		"commands": commands, "scope": map[string]string{"type": "all_private_chats"},
	}, nil, 10*time.Second)
}

// SetCommands fills the menu in groups, for everybody.
func (c *Client) SetCommands(ctx context.Context, commands []Command) error {
	return c.call(ctx, "setMyCommands", map[string]any{"commands": commands}, nil, 10*time.Second)
}

// Popup answers a pressed button with a small window, of at most 200
// characters, that only the person who pressed it sees.
func (c *Client) Popup(ctx context.Context, id, text string) error {
	if r := []rune(text); len(r) > 200 {
		text = string(r[:199]) + "…"
	}
	return c.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": text, "show_alert": true}, nil, 10*time.Second)
}

// AnswerCallback stops the spinner on a pressed button, with an optional note.
func (c *Client) AnswerCallback(ctx context.Context, id, note string) error {
	return c.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": note}, nil, 10*time.Second)
}

func (c *Client) call(ctx context.Context, method string, params any, out any, timeout time.Duration) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.post(ctx, method, "application/json", bytes.NewReader(body), out, timeout)
}

func (c *Client) post(ctx context.Context, method, contentType string, body io.Reader, out any, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/bot"+c.token+"/"+method, body)
	if err != nil {
		return errors.New("telegram: invalid API address or token")
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // drops the URL, and the token with it
		}
		return fmt.Errorf("could not reach Telegram: %w", err)
	}
	defer resp.Body.Close()

	var env struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		ErrorCode   int             `json:"error_code"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter      int   `json:"retry_after"`
			MigrateToChatID int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&env); err != nil {
		return fmt.Errorf("telegram: unexpected response (status %d)", resp.StatusCode)
	}
	if !env.OK {
		return &Error{
			Code:        env.ErrorCode,
			Description: env.Description,
			RetryAfter:  time.Duration(env.Parameters.RetryAfter) * time.Second,
			MigrateTo:   env.Parameters.MigrateToChatID,
		}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(env.Result, out)
}
