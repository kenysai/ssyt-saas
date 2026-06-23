package client

import (
	"context"
)

// MessageRequest represents a message send request
type MessageRequest struct {
	ToUser  string       `json:"touser"`   // User IDs, separated by |, or "@all"
	ToParty string       `json:"toparty"`  // Department IDs, separated by |
	ToTag   string       `json:"totag"`    // Tag IDs, separated by |
	MsgType string       `json:"msgtype"`  // text, image, voice, video, file, textcard, news, mpnews, markdown
	AgentID int          `json:"agentid"`
	Text    *TextMessage `json:"text,omitempty"`
}

// TextMessage represents text message content
type TextMessage struct {
	Content string `json:"content"`
}

// MessageResponse represents message send response
type MessageResponse struct {
	APIResponse
	InvalidUser  string `json:"invaliduser"`
	InvalidParty string `json:"invalidparty"`
	InvalidTag   string `json:"invalidtag"`
}

// SendMessage sends an application message
func (c *Client) SendMessage(ctx context.Context, req *MessageRequest) (*MessageResponse, error) {
	req.AgentID = c.cfg.AgentID
	var result MessageResponse
	err := c.Post(ctx, "/message/send", req, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SendTextMessage sends a simple text message to users
func (c *Client) SendTextMessage(ctx context.Context, toUser string, content string) (*MessageResponse, error) {
	return c.SendMessage(ctx, &MessageRequest{
		ToUser:  toUser,
		MsgType: "text",
		Text:    &TextMessage{Content: content},
	})
}