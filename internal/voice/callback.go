package voice

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TwilioCaller places outbound calls through Twilio's REST API, so a farmer
// can get a call back instead of paying for one.
type TwilioCaller struct {
	AccountSID string
	AuthToken  string
	From       string // our Twilio number
	AnswerURL  string // TwiML that starts the call, e.g. PUBLIC_URL/voice/incoming
	BaseURL    string
	Client     *http.Client
}

// NewTwilioCaller returns a caller with a short timeout. answerURL is where Twilio fetches the call script.
func NewTwilioCaller(sid, token, from, answerURL string) *TwilioCaller {
	return &TwilioCaller{AccountSID: sid, AuthToken: token, From: from,
		AnswerURL: answerURL,
		BaseURL:   "https://api.twilio.com", Client: &http.Client{Timeout: 10 * time.Second}}
}

// CallBack asks Twilio to ring the farmer and connect them to the voice menu.
func (c *TwilioCaller) CallBack(ctx context.Context, to string) error {
	// Twilio trial accounts reject optional parameters such as Method; POST is the default anyway.
	form := url.Values{"To": {to}, "From": {c.From}, "Url": {c.AnswerURL}}
	endpoint := fmt.Sprintf("%s/2010-04-01/Accounts/%s/Calls.json", c.BaseURL, url.PathEscape(c.AccountSID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build call request: %w", err)
	}
	req.SetBasicAuth(c.AccountSID, c.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.Client.Do(req)
	if err != nil {
		return fmt.Errorf("place call: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		var e struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&e) // best effort: the status alone is still reported
		return fmt.Errorf("place call: twilio status %d, code %d: %s", resp.StatusCode, e.Code, e.Message)
	}
	return nil
}
