package onebot

import (
	"context"
	"fmt"
	"strconv"

	"github.com/zjutjh/onebot-sdk/api"
	"github.com/zjutjh/onebot-sdk/event"
	"github.com/zjutjh/onebot-sdk/message"
)

// GetForwardContent 按转发 ID(resId 或数值消息 ID 字符串)拉取合并转发消息内容。
// 归一化管线在两端事件缺少转发内容时调用；直接调用不递归补拉。
func (c *Client) GetForwardContent(ctx context.Context, id string) ([]message.ForwardNode, error) {
	var res struct {
		Messages []message.ForwardNode `json:"messages"`
	}
	params := struct {
		ID string `json:"id"`
	}{ID: id}
	if err := c.Call(ctx, "get_forward_msg", params, &res); err != nil {
		return nil, fmt.Errorf("拉取合并转发内容失败: %w", err)
	}
	return res.Messages, nil
}

// EmojiReaction 是归一化后的消息表情回应。
type EmojiReaction = event.EmojiReaction

// GetMessageReactions 读取消息的表情回应。
// NapCat 走 get_msg 的 emoji_likes_list,SnowLuma 走独立的 get_msg_emoji_likes;
// 未知后端不支持该能力,返回错误而不是猜测。
func (c *Client) GetMessageReactions(ctx context.Context, messageID int64) ([]EmojiReaction, error) {
	d := c.currentDialect(ctx)
	switch {
	case d.ReactionsViaGetMsg:
		var res struct {
			EmojiLikesList []struct {
				EmojiID  string `json:"emoji_id"`
				LikesCnt string `json:"likes_cnt"`
			} `json:"emoji_likes_list"`
		}
		if err := c.Call(ctx, "get_msg", map[string]any{"message_id": messageID}, &res); err != nil {
			return nil, fmt.Errorf("读取消息表情回应失败: %w", err)
		}
		out := make([]EmojiReaction, 0, len(res.EmojiLikesList))
		for _, item := range res.EmojiLikesList {
			count, err := strconv.ParseInt(item.LikesCnt, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("解析表情回应数量失败: %w", err)
			}
			out = append(out, EmojiReaction{EmojiID: item.EmojiID, Count: count})
		}
		return out, nil
	case d.EmojiLikesAction:
		var res []EmojiReaction
		if err := c.Call(ctx, "get_msg_emoji_likes", map[string]any{"message_id": messageID}, &res); err != nil {
			return nil, fmt.Errorf("读取消息表情回应失败: %w", err)
		}
		return res, nil
	default:
		return nil, fmt.Errorf("当前后端(%s)不支持读取消息表情回应", d.Name)
	}
}

// SetFriendRequest 处理好友请求。
// approve 为 true 时通过请求;remark 仅 NapCat 支持,其余后端静默忽略。
func (c *Client) SetFriendRequest(ctx context.Context, flag string, approve bool, remark string) error {
	d := c.currentDialect(ctx)
	params := map[string]any{
		"flag":    flag,
		"approve": approve,
	}
	if remark != "" && d.FriendRemark {
		params["remark"] = remark
	}
	return c.Call(ctx, "set_friend_add_request", params, nil)
}

// GetGroupHistory 读取最新一页群历史，不提供分页锚点，也不触发转发补拉。
// count 为 0 时取 20，否则必须在 1 至 200 之间；保留后端消息顺序。
func (c *Client) GetGroupHistory(ctx context.Context, groupID message.ID, count int) ([]api.GetMsgResponse, error) {
	return c.getLatestHistory(ctx, "get_group_msg_history", "group_id", groupID, count)
}

// GetPrivateHistory 读取最新一页私聊历史，count 和补拉行为与 GetGroupHistory 相同。
func (c *Client) GetPrivateHistory(ctx context.Context, userID message.ID, count int) ([]api.GetMsgResponse, error) {
	return c.getLatestHistory(ctx, "get_friend_msg_history", "user_id", userID, count)
}

func (c *Client) getLatestHistory(ctx context.Context, action, targetField string, targetID message.ID, count int) ([]api.GetMsgResponse, error) {
	if targetID <= 0 {
		return nil, fmt.Errorf("%s 必须为正数", targetField)
	}
	if count == 0 {
		count = 20
	}
	if count < 1 || count > 200 {
		return nil, fmt.Errorf("历史消息数量必须在 1 至 200 之间")
	}
	d := c.currentDialect(ctx)
	if !d.LatestHistory {
		return nil, fmt.Errorf("当前后端(%s)不支持读取最新历史", d.Name)
	}
	params := map[string]any{targetField: targetID, "count": count}
	if d.HistoryParseMultMsg {
		params["parse_mult_msg"] = true
	}
	var res struct {
		Messages []api.GetMsgResponse `json:"messages"`
	}
	if err := c.Call(ctx, action, params, &res); err != nil {
		return nil, fmt.Errorf("读取最新历史失败: %w", err)
	}
	return res.Messages, nil
}

// MarkMessageRead 按真实消息 ID 标记其会话已读，负数合法。
func (c *Client) MarkMessageRead(ctx context.Context, messageID message.ID) error {
	if messageID == 0 {
		return fmt.Errorf("message_id 不能为零")
	}
	d := c.currentDialect(ctx)
	if !d.MessageRead {
		return fmt.Errorf("当前后端(%s)不支持按消息标记已读", d.Name)
	}
	return c.Call(ctx, "mark_msg_as_read", map[string]any{"message_id": messageID}, nil)
}

// GetOnlineClients 读取后端提供的在线设备，NapCat 当前可能仅返回空数组。
func (c *Client) GetOnlineClients(ctx context.Context) (api.GetOnlineClientsResponse, error) {
	d := c.currentDialect(ctx)
	if !d.OnlineClients {
		return nil, fmt.Errorf("当前后端(%s)不支持读取在线设备", d.Name)
	}
	if d.OnlineClientsWrapped {
		var res struct {
			Clients api.GetOnlineClientsResponse `json:"clients"`
		}
		if err := c.Call(ctx, "get_online_clients", nil, &res); err != nil {
			return nil, err
		}
		return res.Clients, nil
	}
	var res api.GetOnlineClientsResponse
	if err := c.Call(ctx, "get_online_clients", nil, &res); err != nil {
		return nil, err
	}
	return res, nil
}

// GetRKeys 读取下载密钥，统一类别和创建时间，不缓存或记录密钥。
func (c *Client) GetRKeys(ctx context.Context) (api.GetRkeyResponse, error) {
	d := c.currentDialect(ctx)
	if !d.RKeys {
		return nil, fmt.Errorf("当前后端(%s)不支持读取下载密钥", d.Name)
	}
	if d.NumericRKeyType {
		var res []struct {
			Type      int64   `json:"type"`
			Rkey      string  `json:"rkey"`
			CreatedAt float64 `json:"create_time"`
			TTL       float64 `json:"ttl"`
		}
		if err := c.Call(ctx, "get_rkey", nil, &res); err != nil {
			return nil, err
		}
		out := make(api.GetRkeyResponse, 0, len(res))
		for _, item := range res {
			kind := strconv.FormatInt(item.Type, 10)
			switch item.Type {
			case 10:
				kind = "private"
			case 20:
				kind = "group"
			}
			out = append(out, api.GetRkeyResponseItem{Type: kind, Rkey: item.Rkey, CreatedAt: item.CreatedAt, TTL: item.TTL})
		}
		return out, nil
	}
	var res api.GetRkeyResponse
	if err := c.Call(ctx, "get_rkey", nil, &res); err != nil {
		return nil, err
	}
	return res, nil
}
